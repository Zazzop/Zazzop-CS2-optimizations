package cs2

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// Crosshair share codes as CS2 writes them since the crosshair rework of
// September 2026: "CS" and 44 characters, 33 bytes in base 57, least
// significant character first. Valve does not document the format. This
// reading was checked against twelve public codes of professional players and
// the settings they publish (31 December 2026).
//
// Where the outline, the T style and "follow recoil" are stored is not known,
// so codes are neither read nor written for crosshairs that use them.
const (
	codeAlphabet = "ABCDEFGHJKLMNOPQRSTUVWXYZabcdefhijkmnopqrstuvwxyz23456789"
	codeChars    = 44
	codeBytes    = 33
)

// ErrShareCode means that a text is not a crosshair code cs2opt can read.
var ErrShareCode = errors.New("not a readable crosshair share code")

// codeDynamics are the known encodings of the three settings that only matter
// for moving crosshairs: inner opacity, outer opacity, split ratio.
var codeDynamics = []struct {
	raw                 [3]byte
	inner, outer, ratio string
}{
	{[3]byte{128, 145, 12}, "0", "1", "1"},
	{[3]byte{133, 145, 12}, "0.1", "1", "1"},
	{[3]byte{242, 195, 3}, "1", "0.45", "0.3"},
}

// DecodeShareCode reads the crosshair settings in a share code. The three
// opacity and ratio settings are left out when their encoding is not known.
func DecodeShareCode(code string) (map[string]string, error) {
	body, ok := strings.CutPrefix(strings.TrimSpace(code), "CS")
	if strings.HasPrefix(body, "GO-") {
		return nil, fmt.Errorf("%w: codes with dashes are from before September 2026, CS2 no longer uses them", ErrShareCode)
	}
	if !ok || len(body) != codeChars {
		return nil, fmt.Errorf("%w: it must be CS and %d characters", ErrShareCode, codeChars)
	}
	n, base := new(big.Int), big.NewInt(int64(len(codeAlphabet)))
	for i := len(body) - 1; i >= 0; i-- {
		d := strings.IndexByte(codeAlphabet, body[i])
		if d < 0 {
			return nil, fmt.Errorf("%w: the character %q does not occur in codes", ErrShareCode, body[i])
		}
		n.Add(n.Mul(n, base), big.NewInt(int64(d)))
	}
	if n.BitLen() > codeBytes*8 {
		return nil, ErrShareCode
	}
	b := n.FillBytes(make([]byte, codeBytes))
	if b[0] != 0 || b[1] != codeSum(b) || b[2] != 1 {
		return nil, fmt.Errorf("%w: its checksum is wrong, copy the whole code again", ErrShareCode)
	}
	num := func(i int) string { return strconv.Itoa(int(b[i])) }
	out := map[string]string{
		"cl_crosshair_screen_height":        strconv.Itoa(int(b[3]) | int(b[4])<<8),
		"cl_crosshairstyle":                 strconv.Itoa(int(b[5] & 0x0F)),
		"cl_crosshairdot":                   strconv.Itoa(int(b[5] >> 6 & 1)),
		"cl_crosshaircolor_r":               num(6),
		"cl_crosshaircolor_g":               num(7),
		"cl_crosshaircolor_b":               num(8),
		"cl_crosshaircolor_a":               num(9),
		"cl_crosshair_thickness":            num(14),
		"cl_crosshair_gap":                  strconv.Itoa(int(int16(uint16(b[15]) | uint16(b[16])<<8))),
		"cl_crosshair_length":               num(17),
		"cl_crosshair_dynamic_spread_limit": num(18),
		"cl_crosshair_dynamic_splitdist":    num(19),
	}
	for _, d := range codeDynamics {
		if slices.Equal(d.raw[:], b[20:23]) {
			out["cl_crosshair_dynamic_splitalpha_innermod"] = d.inner
			out["cl_crosshair_dynamic_splitalpha_outermod"] = d.outer
			out["cl_crosshair_dynamic_maxdist_splitratio"] = d.ratio
		}
	}
	return out, nil
}

// EncodeShareCode writes the share code of a crosshair. The error says which
// setting cannot be expressed.
func EncodeShareCode(settings map[string]string) (string, error) {
	var bad error
	get := func(name string, lo, hi int) int {
		v, ok := settings[name]
		if !ok {
			if bad == nil {
				bad = fmt.Errorf("%s is missing", name)
			}
			return 0
		}
		f, err := strconv.ParseFloat(v, 64)
		if n := int(f); err == nil && float64(n) == f && n >= lo && n <= hi {
			return n
		}
		if bad == nil {
			bad = fmt.Errorf("%s %s does not fit in a share code", name, v)
		}
		return 0
	}
	for _, name := range []string{"cl_crosshair_drawoutline", "cl_crosshair_t", "cl_crosshair_recoil"} {
		if v, ok := settings[name]; ok && !sameValue(v, "0") {
			return "", fmt.Errorf("%s is on, and where a share code stores it is not known", name)
		}
	}
	b := make([]byte, codeBytes)
	b[2] = 1
	h := get("cl_crosshair_screen_height", 240, 65535)
	b[3], b[4] = byte(h), byte(h>>8)
	b[5] = byte(get("cl_crosshairstyle", 0, 9) | get("cl_crosshairdot", 0, 1)<<6)
	for i, ch := range []string{"r", "g", "b", "a"} {
		b[6+i] = byte(get("cl_crosshaircolor_"+ch, 0, 255))
	}
	b[13] = 255
	b[14] = byte(get("cl_crosshair_thickness", 0, 32))
	g := uint16(int16(get("cl_crosshair_gap", -3840, 3840)))
	b[15], b[16] = byte(g), byte(g>>8)
	b[17] = byte(get("cl_crosshair_length", 0, 255))
	b[18] = byte(get("cl_crosshair_dynamic_spread_limit", 0, 255))
	b[19] = byte(get("cl_crosshair_dynamic_splitdist", 0, 127))
	if bad != nil {
		return "", bad
	}
	known := false
	for _, d := range codeDynamics {
		if sameValue(settings["cl_crosshair_dynamic_splitalpha_innermod"], d.inner) &&
			sameValue(settings["cl_crosshair_dynamic_splitalpha_outermod"], d.outer) &&
			sameValue(settings["cl_crosshair_dynamic_maxdist_splitratio"], d.ratio) {
			copy(b[20:23], d.raw[:])
			known = true
		}
	}
	if !known {
		return "", errors.New("how a share code stores these split opacity values is not known")
	}
	b[23] = 90
	b[1] = codeSum(b)
	n, base, m := new(big.Int).SetBytes(b), big.NewInt(int64(len(codeAlphabet))), new(big.Int)
	out := []byte("CS")
	for range codeChars {
		n.DivMod(n, base, m)
		out = append(out, codeAlphabet[m.Int64()])
	}
	return string(out), nil
}

func codeSum(b []byte) byte {
	var s byte
	for _, x := range b[2:] {
		s += x
	}
	return s
}
