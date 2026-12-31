package app

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

var updateDocs = flag.Bool("update-docs", false, "write the command reference into docs/USAGE.md")

func readDoc(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

const (
	refStart = "<!-- commands: written by go test ./internal/app -run TestUsage -update-docs -->\n"
	refEnd   = "<!-- /commands -->"
)

// commandReference lists every command of the command table, by group.
func commandReference() string {
	a := Build()
	cell := func(s string) string { return strings.ReplaceAll(s, "|", `\|`) }
	var b strings.Builder
	last := ""
	for _, c := range a.Commands() {
		if c.Hidden {
			continue
		}
		if g, _, _ := strings.Cut(c.Path, " "); g != last {
			last = g
			fmt.Fprintf(&b, "\n### %s\n\n%s.\n\n| Command | What it does | Changes the PC |\n|---|---|---|\n", g, a.GroupText(g))
		}
		text, changes := c.Summary, ""
		if c.AliasOf != "" {
			text = "Same as `cs2opt " + c.AliasOf + "`"
		}
		if c.Mutates {
			changes = "with `--apply`"
		}
		fmt.Fprintf(&b, "| `cs2opt %s` | %s | %s |\n", c.Path, cell(text), changes)
	}
	return b.String() + "\n"
}

// The reference is generated, so it can neither miss a command nor name one
// that does not exist.
func TestUsageMatchesCommandTable(t *testing.T) {
	usage := readDoc(t, "docs/USAGE.md")
	head, rest, ok := strings.Cut(usage, refStart)
	old, tail, ok2 := strings.Cut(rest, refEnd)
	if !ok || !ok2 {
		t.Fatal("docs/USAGE.md has lost the markers of the command reference")
	}
	want := commandReference()
	if old == want {
		return
	}
	if !*updateDocs {
		t.Fatal("the command reference in docs/USAGE.md is out of date. Run: go test ./internal/app -run TestUsage -update-docs")
	}
	if err := os.WriteFile(filepath.Join("..", "..", "docs", "USAGE.md"), []byte(head+refStart+want+refEnd+tail), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChangelogHasThisVersion(t *testing.T) {
	if !strings.Contains(readDoc(t, "CHANGELOG.md"), "## "+core.Version) {
		t.Errorf("CHANGELOG.md has no section for %s", core.Version)
	}
}

// Every example in the documents must name a command and flags that exist.
func TestExamplesInDocsExist(t *testing.T) {
	global := map[string]bool{"apply": true, "yes": true, "json": true, "out": true, "no-color": true, "verbose": true, "quiet": true, "help": true}
	a := Build()
	n := 0
	for _, doc := range []string{"README.md", "docs/USAGE.md", "docs/INSTALLATION.md", "docs/SAFETY_AND_ROLLBACK.md", "docs/BENCHMARK_METHODOLOGY.md"} {
		code := false
		for _, line := range strings.Split(readDoc(t, doc), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				code = !code
			}
			if !code {
				continue
			}
			line, _, _ = strings.Cut(strings.TrimSpace(line), "#")
			f := strings.Fields(line)
			if len(f) < 2 || f[0] != "cs2opt" || strings.ContainsAny(f[1], "<[") || f[1] == "help" || strings.HasPrefix(f[1], "-") {
				continue
			}
			n++
			cmd, rest := a.Resolve(f[1:])
			if cmd == nil {
				t.Errorf("%s: no such command: %s", doc, line)
				continue
			}
			tc := cli.NewTestCtx(t.TempDir(), "", false)
			var fs *flag.FlagSet
			tc.OnFlags = func(x *flag.FlagSet) { fs = x }
			_ = cmd.Run(tc.Ctx, []string{"--help"})
			for _, w := range rest {
				if name, isFlag := strings.CutPrefix(w, "--"); isFlag {
					name, _, _ = strings.Cut(name, "=")
					if !global[name] && (fs == nil || fs.Lookup(name) == nil) {
						t.Errorf("%s: %s has no flag --%s", doc, cmd.Path, name)
					}
				}
			}
		}
	}
	if n < 40 {
		t.Errorf("only %d examples were found", n)
	}
}
