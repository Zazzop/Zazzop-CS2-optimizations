package cli

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func aliasApp(got *[]string) *App {
	a := NewApp()
	a.Group("system", "x")
	a.Add(&Command{Path: "system services", Summary: "s", Mutates: true, Run: func(_ *Ctx, args []string) error {
		*got = args
		return nil
	}}, &Command{Path: "fail", Summary: "f", Run: func(*Ctx, []string) error { return errors.New("kaput") }},
		&Command{Path: "late", Summary: "f", Run: func(c *Ctx, _ []string) error {
			_ = c.UI.EmitJSON(1)
			return errors.New("after output")
		}},
		&Command{Path: "boom", Summary: "f", Run: func(*Ctx, []string) error { panic("x") }})
	a.Alias("windows services", "system services", "--all")
	return a
}

func TestAlias(t *testing.T) {
	var got []string
	a := aliasApp(&got)
	tc := NewTestCtx(t.TempDir(), "", false)
	if code := a.Execute(tc.Ctx, []string{"windows", "services", "--x", "1"}); code != ExitOK {
		t.Fatal(code)
	}
	if !reflect.DeepEqual(got, []string{"--all", "--x", "1"}) {
		t.Errorf("args %v", got)
	}
	c, _ := a.Lookup("windows services")
	if !c.Mutates || c.AliasOf != "system services" {
		t.Errorf("alias lost the Mutates mark: %+v", c)
	}
	for _, m := range a.menuCommands(MenuItem{Prefixes: []string{"windows", "system"}}) {
		if m.AliasOf != "" {
			t.Error("alias shown in the menu")
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("alias to an unknown command must panic at start-up")
		}
	}()
	a.Alias("x", "does not exist")
}

// Every --json invocation writes exactly one JSON document, also on failure.
func TestStructuredErrors(t *testing.T) {
	var sink []string
	a := aliasApp(&sink)
	for _, x := range []struct{ argv, code string }{
		{"fail", "failed"}, {"boom", "internal"}, {"nosuch", "usage"},
	} {
		tc := NewTestCtx(t.TempDir(), "", false)
		tc.SetJSON(true)
		a.Execute(tc.Ctx, []string{x.argv})
		var e ErrorInfo
		if err := json.Unmarshal(tc.Stdout.Bytes(), &e); err != nil || e.Error.Code != x.code || e.Error.Message == "" {
			t.Errorf("%s: %v %s", x.argv, err, tc.Stdout)
		}
	}
	tc := NewTestCtx(t.TempDir(), "", false)
	tc.SetJSON(true)
	if a.Execute(tc.Ctx, []string{"late"}) != ExitError || strings.TrimSpace(tc.Stdout.String()) != "1" {
		t.Errorf("error document appended to a result: %s", tc.Stdout)
	}
}

func TestSuggest(t *testing.T) {
	var sink []string
	a := aliasApp(&sink)
	if s := a.suggest([]string{"system", "servces"}); len(s) == 0 || s[0] != "system services" {
		t.Errorf("suggestion %v", s)
	}
	if s := a.suggest([]string{"zzzzzzzz"}); len(s) != 0 {
		t.Errorf("nonsense suggestion %v", s)
	}
}

func TestMistypedSubcommandIsAnError(t *testing.T) {
	var sink []string
	a := aliasApp(&sink)
	for argv, want := range map[string]int{"system": ExitOK, "system --help": ExitOK, "system servces": ExitUsage, "system servces --help": ExitUsage} {
		tc := NewTestCtx(t.TempDir(), "", false)
		if code := a.Execute(tc.Ctx, strings.Fields(argv)); code != want {
			t.Errorf("%q: exit %d, want %d", argv, code, want)
		}
		if want == ExitUsage && !strings.Contains(tc.Stderr.String(), "system services") {
			t.Errorf("%q: no suggestion in %q", argv, tc.Stderr)
		}
	}
}

func TestPreviewAndLogLevelFlags(t *testing.T) {
	if _, _, err := ParseGlobal([]string{"x", "--preview", "--apply"}); !errors.Is(err, ErrUsage) {
		t.Errorf("--preview --apply: %v", err)
	}
	if o, rest, err := ParseGlobal([]string{"x", "--preview"}); err != nil || !o.Preview || o.Apply || len(rest) != 1 {
		t.Errorf("%+v %v %v", o, rest, err)
	}
	if _, _, err := ParseGlobal([]string{"--log-level", "loud"}); !errors.Is(err, ErrUsage) {
		t.Errorf("bad level: %v", err)
	}
	if o, _, _ := ParseGlobal([]string{"-v"}); o.LogLevel != "debug" {
		t.Errorf("-v level %q", o.LogLevel)
	}
	if o, _, _ := ParseGlobal([]string{"--log-level=warn", "-v"}); o.LogLevel != "warn" {
		t.Errorf("explicit level lost: %q", o.LogLevel)
	}
}

func TestCollectJSONNests(t *testing.T) {
	tc := NewTestCtx(t.TempDir(), "", false)
	tc.SetJSON(true)
	docs, _ := tc.UI.CollectJSON(func() error {
		_ = tc.UI.EmitJSON("a")
		in, _ := tc.UI.CollectJSON(func() error { return tc.UI.EmitJSON("inner") })
		if len(in) != 1 {
			t.Error("inner capture")
		}
		return tc.UI.EmitJSON("b")
	})
	if len(docs) != 2 || tc.Stdout.Len() != 0 || tc.UI.Emitted() {
		t.Errorf("docs %v stdout %q", docs, tc.Stdout)
	}
}
