package webui_test

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/app"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

var static = os.DirFS("static")

// staticFiles returns every file with one of the endings.
func staticFiles(t *testing.T, endings ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(static, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.Contains(endings, path.Ext(p)) {
			return err
		}
		b, err := fs.ReadFile(static, p)
		out[p] = string(b)
		return err
	})
	if err != nil || len(out) == 0 {
		t.Fatal("no files: ", err)
	}
	return out
}

func texts(t *testing.T, lang string) map[string]string {
	t.Helper()
	b, err := fs.ReadFile(static, "strings/"+lang+".json")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(lang, ": ", err)
	}
	return m
}

func TestTextsInBothLanguages(t *testing.T) {
	en, tr := texts(t, "en"), texts(t, "tr")
	hole := regexp.MustCompile(`\{\w+\}`)
	holes := func(s string) []string { l := hole.FindAllString(s, -1); slices.Sort(l); return slices.Compact(l) }
	for k, v := range en {
		if tr[k] == "" || v == "" {
			t.Errorf("%s: en %q, tr %q", k, v, tr[k])
		} else if !slices.Equal(holes(v), holes(tr[k])) {
			t.Errorf("%s: different placeholders: %q and %q", k, v, tr[k])
		}
	}
	for k := range tr {
		if _, ok := en[k]; !ok {
			t.Errorf("%s: only in Turkish", k)
		}
	}
	used := regexp.MustCompile(`\bt\('([^']+)'\s*[,)]`)
	// t('kind.' + x) and t(`kind.${x}`): at least one text must start like this.
	start := regexp.MustCompile("\\bt\\((?:'([^']+)' \\+|`([^`$]+)\\$\\{)")
	n := 0
	for file, src := range staticFiles(t, ".js") {
		for _, m := range used.FindAllStringSubmatch(src, -1) {
			n++
			if _, ok := en[m[1]]; !ok {
				t.Errorf("%s: no text %q", file, m[1])
			}
		}
		for _, m := range start.FindAllStringSubmatch(src, -1) {
			prefix := m[1] + m[2]
			if !slices.ContainsFunc(slices.Collect(maps.Keys(en)), func(k string) bool { return strings.HasPrefix(k, prefix) }) {
				t.Errorf("%s: no text starts with %q", file, prefix)
			}
		}
	}
	if n < 500 {
		t.Errorf("only %d uses found: did the way texts are used change?", n)
	}
}

// Results of commands contain names of files, programs and servers. They must
// never be read as markup or code. The CSP would stop most of this, too late.
func TestNoMarkupFromStrings(t *testing.T) {
	js := regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|createContextualFragment|DOMParser|document\.write|\beval\(|new Function|setAttribute\('(?:style|on)|javascript:|\bstyle: ?['"` + "`" + `]`)
	for file, src := range staticFiles(t, ".js") {
		if m := js.FindString(src); m != "" {
			t.Errorf("%s uses %s", file, m)
		}
	}
	html := regexp.MustCompile(`(?i)<style|\sstyle=|\son\w+=|<script(?:\s[^>]*)?>[^<]`)
	for file, src := range staticFiles(t, ".html", ".svg") {
		if m := html.FindString(src); m != "" {
			t.Errorf("%s has %q", file, m)
		}
	}
	outside := regexp.MustCompile(`(?:src|href)="(?:https?:)?//|url\(\s*['"]?(?:https?:)?//|@import|fetch\(['"` + "`" + `]https?:`)
	for file, src := range staticFiles(t, ".html", ".css", ".js", ".svg") {
		if m := outside.FindString(src); m != "" {
			t.Errorf("%s loads from outside: %q", file, m)
		}
	}
}

func TestReferencedFilesExist(t *testing.T) {
	exists := func(from, name string) {
		if _, err := fs.Stat(static, name); err != nil {
			t.Errorf("%s: %s does not exist", from, name)
		}
	}
	reached := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?:src|href)="([^"#]+)"`).FindAllStringSubmatch(staticFiles(t, ".html")["index.html"], -1) {
		exists("index.html", m[1])
		reached[m[1]] = true
	}
	scripts := staticFiles(t, ".js")
	imports := regexp.MustCompile(`(?m)(?:from|import)\s*\(?'(\.[^']+)'`)
	for file, src := range scripts {
		for _, m := range imports.FindAllStringSubmatch(src, -1) {
			exists(file, path.Join(path.Dir(file), m[1]))
			reached[path.Join(path.Dir(file), m[1])] = true
		}
	}
	for file := range scripts {
		if !reached[file] {
			t.Errorf("%s is never loaded", file)
		}
	}
	sprite, err := fs.ReadFile(static, "icons.svg")
	if err != nil {
		t.Fatal(err)
	}
	icons := regexp.MustCompile(`\bicon(?:: |\()'([a-z-]+)'`)
	for file, src := range scripts {
		for _, m := range icons.FindAllStringSubmatch(src, -1) {
			if !strings.Contains(string(sprite), `id="`+m[1]+`"`) {
				t.Errorf("%s: no icon %q", file, m[1])
			}
		}
	}
}

// screenCommands are the commands that screens name in the source.
func screenCommands(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	re := regexp.MustCompile(`(?:\bpath: |\b(?:has|read|start|command)\()'([a-z0-9][a-z0-9 -]*)'`)
	for file, src := range staticFiles(t, ".js") {
		for _, m := range re.FindAllStringSubmatch(src, -1) {
			out[m[1]] = file
		}
	}
	return out
}

// A command that this build does not have must be guarded: the screen asks
// has('...') first, or reader() and runner() say "not in this version".
func TestScreensCallKnownCommands(t *testing.T) {
	a := app.Build()
	used := screenCommands(t)
	if len(used) < 80 {
		t.Fatalf("only %d commands found: did the way they are called change?", len(used))
	}
	guarded := map[string]bool{}
	for _, src := range staticFiles(t, ".js") {
		for _, m := range regexp.MustCompile(`has\('([^']+)'\)|(?:reader|runner)\(\{[^}]*?path: '([^']+)'`).FindAllStringSubmatch(src, -1) {
			guarded[m[1]+m[2]] = true
		}
	}
	for name, file := range used {
		cmd, rest := a.Resolve(strings.Fields(name))
		if cmd != nil && len(rest) == 0 {
			continue
		}
		if !guarded[name] {
			t.Errorf("%s calls %q: no such command, and nothing guards it", file, name)
		} else {
			t.Logf("%s: %q is not in this build; its part is hidden", file, name)
		}
	}
}

// The change dialog may only be opened for commands that take --apply.
func TestChangesAreChangingCommands(t *testing.T) {
	a := app.Build()
	re := regexp.MustCompile(`(?:change|changeButton)\([^{;]*\{ path: '([a-z0-9 -]+)'`)
	n := 0
	for file, src := range staticFiles(t, ".js") {
		for _, m := range re.FindAllStringSubmatch(src, -1) {
			n++
			cmd, rest := a.Resolve(strings.Fields(m[1]))
			if cmd != nil && len(rest) == 0 && !changes(cmd) {
				t.Errorf("%s opens the change dialog for %q, which changes nothing", file, m[1])
			}
		}
	}
	if n < 20 {
		t.Errorf("only %d found", n)
	}
}

func changes(c *cli.Command) bool {
	return c.Mutates || c.Path == "data repair" || c.Path == "data restore"
}
