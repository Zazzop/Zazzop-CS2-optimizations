package engine

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// ParseData reads a PowerShell data file (.psd1): tables, lists, text,
// numbers, $true, $false and $null, which is all the engine's files use. With
// it the profiles and the list of possible changes are known without starting
// PowerShell. Tables become map[string]any, lists []any, numbers int64 or
// float64.
func ParseData(src []byte) (map[string]any, error) {
	p := &dataParser{s: []rune(strings.TrimPrefix(string(src), "\ufeff")), line: 1}
	p.space(true)
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	p.space(true)
	m, ok := v.(map[string]any)
	if !ok || p.i < len(p.s) {
		return nil, p.fail("expected one table")
	}
	return m, nil
}

type dataParser struct {
	s    []rune
	i    int
	line int
}

func (p *dataParser) fail(format string, a ...any) error {
	return fmt.Errorf("line %d: %s", p.line, fmt.Sprintf(format, a...))
}

func (p *dataParser) peek(n int) rune {
	if p.i+n < len(p.s) {
		return p.s[p.i+n]
	}
	return 0
}

func (p *dataParser) next() rune {
	r := p.peek(0)
	p.i++
	if r == '\n' {
		p.line++
	}
	return r
}

// space skips blanks and comments, and with lines also line ends and ";".
func (p *dataParser) space(lines bool) {
	for p.i < len(p.s) {
		switch r := p.peek(0); {
		case r == '#':
			for p.i < len(p.s) && p.peek(0) != '\n' {
				p.next()
			}
		case r == '\n' || r == ';':
			if !lines {
				return
			}
			p.next()
		case unicode.IsSpace(r):
			p.next()
		default:
			return
		}
	}
}

// expression reads one value or several with commas in between.
func (p *dataParser) expression() (any, error) {
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	p.space(false)
	if p.peek(0) != ',' {
		return v, nil
	}
	all := []any{v}
	for p.peek(0) == ',' {
		p.next()
		p.space(true)
		if v, err = p.value(); err != nil {
			return nil, err
		}
		all = append(all, v)
		p.space(false)
	}
	return all, nil
}

func (p *dataParser) value() (any, error) {
	switch r := p.peek(0); {
	case r == '@' && p.peek(1) == '{':
		p.i += 2
		return p.table()
	case r == '@' && p.peek(1) == '(':
		p.i += 2
		return p.list()
	case r == '\'' || r == '"':
		return p.text()
	case r == '$':
		p.next()
		switch w := strings.ToLower(p.word()); w {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		default:
			return nil, p.fail("variable %s is not data", w)
		}
	case r == '-' || r >= '0' && r <= '9':
		return p.number()
	default:
		return nil, p.fail("unexpected %q", r)
	}
}

func (p *dataParser) number() (any, error) {
	w := p.word()
	if p.peek(0) == '.' {
		p.next()
		w += "." + p.word()
		f, err := strconv.ParseFloat(w, 64)
		if err != nil {
			return nil, p.fail("%q is not a number", w)
		}
		return f, nil
	}
	if hex, ok := strings.CutPrefix(strings.ToLower(w), "0x"); ok && len(hex) <= 8 {
		// Windows PowerShell reads these as signed 32-bit numbers: 0xFFFFFFFF is -1.
		if n, err := strconv.ParseUint(hex, 16, 32); err == nil {
			return int64(int32(uint32(n))), nil
		}
	}
	n, err := strconv.ParseInt(w, 10, 64)
	if err != nil {
		return nil, p.fail("%q is not a number", w)
	}
	return n, nil
}

func (p *dataParser) word() string {
	from := p.i
	for r := p.peek(0); r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r); r = p.peek(0) {
		p.i++
	}
	return string(p.s[from:p.i])
}

func (p *dataParser) text() (string, error) {
	quote := p.next()
	var b strings.Builder
	for p.i < len(p.s) {
		r := p.next()
		switch {
		case r == quote && p.peek(0) == quote:
			p.next()
			b.WriteRune(quote)
		case r == quote:
			return b.String(), nil
		case quote == '"' && (r == '$' || r == '`'):
			return "", p.fail("text in double quotes may not hold %q", r)
		default:
			b.WriteRune(r)
		}
	}
	return "", p.fail("text without an end")
}

func (p *dataParser) list() (any, error) {
	out := []any{}
	for {
		p.space(true)
		if p.i >= len(p.s) {
			return nil, p.fail("list without an end")
		}
		if p.peek(0) == ')' {
			p.next()
			return out, nil
		}
		v, err := p.expression()
		if err != nil {
			return nil, err
		}
		// PowerShell unrolls what a line inside @( ) returns, one level deep.
		if l, ok := v.([]any); ok {
			out = append(out, l...)
		} else {
			out = append(out, v)
		}
	}
}

func (p *dataParser) table() (any, error) {
	out := map[string]any{}
	for {
		p.space(true)
		if p.i >= len(p.s) {
			return nil, p.fail("table without an end")
		}
		if p.peek(0) == '}' {
			p.next()
			return out, nil
		}
		key, err := p.key()
		if err != nil {
			return nil, err
		}
		p.space(false)
		if key == "" || p.next() != '=' {
			return nil, p.fail("expected NAME = VALUE")
		}
		if _, twice := out[key]; twice {
			return nil, p.fail("%s is there twice", key)
		}
		p.space(true)
		v, err := p.expression()
		if err != nil {
			return nil, err
		}
		out[key] = v
	}
}

func (p *dataParser) key() (string, error) {
	if r := p.peek(0); r == '\'' || r == '"' {
		return p.text()
	}
	return p.word(), nil
}
