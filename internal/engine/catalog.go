package engine

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
	"sync"

	files "github.com/Zazzop/Zazzop-CS2-optimizations/engine"
)

// Catalog holds the data files of the engine's modules by module name: every
// setting the engine may change. Tests compare it with the Go modules.
var Catalog = sync.OnceValues(func() (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	err := fs.WalkDir(files.Files, "modules", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(p) != ".psd1" {
			return err
		}
		m, err := readData(p)
		if err != nil {
			return err
		}
		out[strings.TrimSuffix(path.Base(p), ".psd1")] = m
		return nil
	})
	return out, err
})

func readData(name string) (map[string]any, error) {
	b, err := files.Files.ReadFile(name)
	if err != nil {
		return nil, err
	}
	m, err := ParseData(b)
	if err != nil {
		return nil, fmt.Errorf("engine/%s: %w", name, err)
	}
	return m, nil
}

// texts returns the strings of a list in a data file.
func texts(v any) []string {
	out := []string{}
	l, _ := v.([]any)
	for _, x := range l {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
