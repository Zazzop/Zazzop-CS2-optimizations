package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

func readDoc(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The command reference must list every command, and must not list commands
// that do not exist.
func TestUsageMatchesCommandTable(t *testing.T) {
	usage := readDoc(t, "docs/USAGE.md")
	a := Build()
	for _, c := range a.Commands() {
		if !c.Hidden && !strings.Contains(usage, "`cs2opt "+c.Path+"`") {
			t.Errorf("docs/USAGE.md does not list: cs2opt %s", c.Path)
		}
	}
	for _, m := range regexp.MustCompile("(?m)^\\| `cs2opt ([a-z0-9 -]+)`").FindAllStringSubmatch(usage, -1) {
		if _, ok := a.Lookup(m[1]); !ok {
			t.Errorf("docs/USAGE.md lists an unknown command: cs2opt %s", m[1])
		}
	}
}

func TestChangelogHasThisVersion(t *testing.T) {
	if !strings.Contains(readDoc(t, "CHANGELOG.md"), "## "+core.Version) {
		t.Errorf("CHANGELOG.md has no section for %s", core.Version)
	}
	if !strings.Contains(readDoc(t, "RELEASE_NOTES.md"), core.Version) {
		t.Errorf("RELEASE_NOTES.md does not mention %s", core.Version)
	}
}
