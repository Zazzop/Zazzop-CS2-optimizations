package cli

import (
	"fmt"
	"strings"
)

// Alias registers another name for an existing command. prefix is put before
// the user's arguments. Aliases run the same code, appear in help marked as
// an alias, and are left out of the interactive menu.
func (a *App) Alias(path, target string, prefix ...string) {
	t, ok := a.Lookup(target)
	if !ok {
		panic("alias " + path + " points to unknown command " + target)
	}
	a.Add(&Command{
		Path: path, Summary: t.Summary, Usage: t.Usage, Mutates: t.Mutates, AliasOf: t.Path,
		Run: func(c *Ctx, args []string) error {
			return t.Run(c, append(append([]string(nil), prefix...), args...))
		},
	})
}

// ErrorInfo is the JSON document printed on stdout when a --json command
// fails before producing a result.
type ErrorInfo struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody describes the failure. Code is stable; Message is for humans.
type ErrorBody struct {
	Code     string `json:"code"` // usage | need_admin | cancelled | failed | internal
	Message  string `json:"message"`
	ExitCode int    `json:"exitCode"`
	Command  string `json:"command,omitempty"`
}

var errorCodes = map[int]string{ExitError: "failed", ExitUsage: "usage", ExitNeedAdmin: "need_admin", ExitCancelled: "cancelled"}

// emitError prints the structured error unless a result was already written
// (stdout holds exactly one document per invocation).
func (c *Ctx) emitError(path, code string, exit int, msg string) {
	if !c.Opts.JSON || c.UI.Emitted() {
		return
	}
	if code == "" {
		code = errorCodes[exit]
	}
	_ = c.UI.EmitJSON(ErrorInfo{ErrorBody{Code: code, Message: msg, ExitCode: exit, Command: path}})
}

// suggest returns known command paths close to the words the user typed.
func (a *App) suggest(args []string) []string {
	var words []string
	for _, w := range args {
		if strings.HasPrefix(w, "-") {
			break
		}
		words = append(words, strings.ToLower(w))
	}
	if len(words) == 0 {
		return nil
	}
	in := strings.Join(words, " ")
	type hit struct {
		path string
		d    int
	}
	var hits []hit
	for _, c := range a.Commands() {
		if c.Hidden {
			continue
		}
		n := min(len(words), len(strings.Fields(c.Path)))
		cut := strings.Join(words[:n], " ")
		if d := editDistance(cut, c.Path); d <= max(1, len(c.Path)/5) {
			hits = append(hits, hit{c.Path, d})
		}
	}
	best := 99
	for _, h := range hits {
		best = min(best, h.d)
	}
	var out []string
	for _, h := range hits {
		if h.d == best && len(out) < 3 {
			out = append(out, h.path)
		}
	}
	if len(out) == 0 {
		if _, ok := a.groups[words[0]]; ok && in != words[0] {
			out = append(out, "help "+words[0])
		}
	}
	return out
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

func unknownCommand(args, near []string) string {
	msg := fmt.Sprintf("unknown command %q", strings.Join(args, " "))
	if len(near) > 0 {
		return msg + " — did you mean: cs2opt " + strings.Join(near, ", cs2opt ") + " ?"
	}
	return msg + " — run 'cs2opt help'"
}
