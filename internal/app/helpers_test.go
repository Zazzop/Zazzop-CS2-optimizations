package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
)

func writeFile(p string) error { return os.WriteFile(p, []byte("x"), 0o644) }

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// jsonDocs counts the JSON documents in b.
func jsonDocs(b []byte) (int, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	for n := 0; ; n++ {
		var v any
		if err := d.Decode(&v); errors.Is(err, io.EOF) {
			return n, nil
		} else if err != nil {
			return n, err
		}
	}
}
