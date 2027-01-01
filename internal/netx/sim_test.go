package netx

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// simNet is a Runner that behaves like a PC: what netsh and the NetAdapter /
// NetSecurity cmdlets set can be read back. Everything else falls through to
// the canned responses. Calls are recorded in the FakeRunner as usual.
type simNet struct {
	*core.FakeRunner
	reg   *core.FakeRegistry
	nic   map[string]string // keyword -> value
	power string            // "true" | "false"
	rules map[string]string // rule name -> comma list
	tcp   map[string]string // tcpState by JSON name
	// ignore makes the driver accept a keyword but keep the old value.
	ignore map[string]bool
	// fail returns an error for calls containing the key.
	fail map[string]error
	// onChange runs after every state change (number of changes so far).
	onChange func(n int)
	changes  int
}

func simulate(tc *cli.TestCtx) *simNet {
	s := &simNet{FakeRunner: tc.Runner, reg: tc.FReg, nic: map[string]string{"*EEE": "1"}, power: "true",
		rules: map[string]string{}, tcp: defaultTCP(), ignore: map[string]bool{}, fail: map[string]error{}}
	tc.Run = s
	return s
}

func defaultTCP() map[string]string {
	return map[string]string{"autoTuning": "Normal", "autoTuningSource": "Local", "congestionProvider": "CUBIC", "receiveSideScaling": "Enabled",
		"receiveSegmentCoalescing": "Enabled", "taskOffload": "Enabled", "ecn": "Enabled", "timestamps": "Disabled", "scalingHeuristics": "Disabled"}
}

var (
	reSimOffload = regexp.MustCompile(`Set-NetOffloadGlobalSetting -(\w+) (\w+)`)
	reSimSet     = regexp.MustCompile(`-RegistryKeyword '([^']+)' -RegistryValue '([^']*)'`)
	reSimGet     = regexp.MustCompile(`\$_\.RegistryKeyword -eq '([^']+)'`)
	reSimRule    = regexp.MustCompile(`-Name '(CS2OPT-Block-[a-z0-9]+)'`)
	reSimAddr    = regexp.MustCompile(`-RemoteAddress @\(([^)]*)\)`)
)

func decodeScript(args []string) string {
	b, err := base64.StdEncoding.DecodeString(args[len(args)-1])
	if err != nil {
		return ""
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

func (s *simNet) changed() {
	s.changes++
	if s.onChange != nil {
		s.onChange(s.changes)
	}
}

func (s *simNet) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	line := name + " " + strings.Join(args, " ")
	script := ""
	if name == "powershell.exe" {
		script = decodeScript(args)
		line = "ps:" + script
	}
	for k, err := range s.fail {
		if err != nil && strings.Contains(line, k) {
			s.Calls = append(s.Calls, line)
			return nil, err
		}
	}
	record := func(out string) ([]byte, error) {
		s.Calls = append(s.Calls, line)
		return []byte(out), nil
	}
	switch {
	case strings.HasPrefix(line, "netsh.exe interface tcp set"):
		k, v, _ := strings.Cut(args[len(args)-1], "=")
		key := map[string]string{"autotuninglevel": "autoTuning", "congestionprovider": "congestionProvider"}[k]
		d, _ := tcpSettingByKey(key)
		if word, ok := d.allows(v); ok && !s.ignore[key] {
			s.tcp[key] = word
		}
		defer s.changed()
		return record("")
	case reSimOffload.MatchString(script):
		m := reSimOffload.FindStringSubmatch(script)
		s.tcp[strings.ToLower(m[1][:1])+m[1][1:]] = m[2]
		defer s.changed()
		return record("")
	case strings.Contains(script, "Get-NetTCPSetting -SettingName Internet"):
		b, _ := json.Marshal(s.tcp)
		return record(string(b))
	case strings.HasPrefix(line, "netsh.exe interface ipv"):
		path := dnsRegPath(args[1], testGUID)
		var addr string
		for _, a := range args {
			if v, ok := strings.CutPrefix(a, "address="); ok {
				addr = v
			}
		}
		if args[2] == "add" {
			old, _ := s.reg.Get("HKLM", path, "NameServer")
			addr = old.Str + "," + addr
		}
		_ = s.reg.Set("HKLM", path, "NameServer", core.String(addr))
		defer s.changed()
		return record("")
	case strings.Contains(script, "Set-NetAdapterAdvancedProperty"):
		m := reSimSet.FindStringSubmatch(script)
		if !s.ignore[m[1]] {
			s.nic[m[1]] = m[2]
		}
		defer s.changed()
		return record("")
	case strings.Contains(script, "Set-CimInstance -Property @{Enable="):
		s.power = "false"
		if strings.Contains(script, "Enable=$true") {
			s.power = "true"
		}
		defer s.changed()
		return record("")
	case reSimGet.MatchString(script):
		v, ok := s.nic[reSimGet.FindStringSubmatch(script)[1]]
		if !ok {
			return record("")
		}
		b, _ := json.Marshal(map[string]string{"Value": v})
		return record(string(b))
	case strings.Contains(script, "ToLowerInvariant()"):
		return record(`{"Value":"` + s.power + `"}`)
	case strings.Contains(script, "New-NetFirewallRule"), strings.Contains(script, "Remove-NetFirewallRule"):
		n := reSimRule.FindStringSubmatch(script)[1]
		delete(s.rules, n)
		if m := reSimAddr.FindStringSubmatch(script); m != nil && !s.ignore[n] {
			s.rules[n] = strings.ReplaceAll(m[1], "'", "")
		}
		defer s.changed()
		return record("")
	case strings.Contains(script, "Get-NetFirewallRule -Name 'CS2OPT-Block-*'"):
		var out []map[string]string
		for n, a := range s.rules {
			out = append(out, map[string]string{"Name": n, "Enabled": "True", "Action": "Block", "Remote": a})
		}
		b, _ := json.Marshal(out)
		if out == nil {
			b = nil
		}
		return record(string(b))
	}
	return s.FakeRunner.Run(ctx, name, args...)
}

var errSim = errors.New("simulated failure")

var okResponse = core.FakeResponse{}

// hookRunner calls do after a command whose line starts with prefix.
type hookRunner struct {
	core.Runner
	prefix string
	do     func()
}

func (h hookRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := h.Runner.Run(ctx, name, args...)
	if strings.HasPrefix(name+" "+strings.Join(args, " "), h.prefix) {
		h.do()
	}
	return out, err
}
