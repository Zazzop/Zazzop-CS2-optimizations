package webui

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// types fixes the content types. Go takes them from the registry, where other
// programs sometimes leave wrong ones, and a script with a wrong type is not run.
var types = map[string]string{
	".html": "text/html; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".json": "application/json; charset=utf-8",
	".svg":  "image/svg+xml",
}

func typed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if t, ok := types[filepath.Ext(r.URL.Path)]; ok {
			w.Header().Set("Content-Type", t)
		}
		next.ServeHTTP(w, r)
	})
}

// prefs are the settings of the window. They live in a file because the port,
// and with it the browser's own storage, changes with every start.
type prefs struct {
	Language string `json:"language"` // "" = language of the browser
}

func (s *server) prefsFile() string { return filepath.Join(s.base.Paths.Data, "window.json") }

func (s *server) readPrefs() prefs {
	var p prefs
	if b, err := os.ReadFile(s.prefsFile()); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}

func (s *server) setPrefs(w http.ResponseWriter, r *http.Request) {
	var p prefs
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&p); err != nil {
		replyError(w, 400, err)
		return
	}
	if p.Language != "" && p.Language != "en" && p.Language != "tr" {
		replyError(w, 400, errors.New("unknown language"))
		return
	}
	if err := core.WriteJSONFile(s.prefsFile(), p); err != nil {
		replyError(w, 500, err)
		return
	}
	reply(w, 200, p)
}

// exportDir is the suggested folder for files that the user exports. The
// window cannot open a file dialog, and commands do not create folders.
func (s *server) exportDir() string {
	d, err := s.base.Paths.Sub("exports")
	if err != nil {
		return s.base.Paths.Data
	}
	return d
}

// show opens a folder or file on the desktop; swapped in tests.
var show = func(path string, dir bool) error {
	if dir {
		return exec.Command("explorer.exe", path).Start()
	}
	if strings.EqualFold(filepath.Ext(path), ".html") {
		verb, _ := windows.UTF16PtrFromString("open")
		file, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_NORMAL)
	}
	return exec.Command("explorer.exe", "/select,", path).Start()
}

// open shows something from the data folder in Explorer, and an HTML report in
// the browser. Nothing outside the data folder is opened.
func (s *server) open(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"` // absolute, or relative to the data folder
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		replyError(w, 400, err)
		return
	}
	p := req.Path
	if !filepath.IsAbs(p) {
		p = filepath.Join(s.base.Paths.Data, p)
	}
	rel, err := filepath.Rel(s.base.Paths.Data, filepath.Clean(p))
	if err != nil || rel == ".." || strings.HasPrefix(rel, `..\`) {
		replyError(w, 403, errors.New("only the data folder of cs2opt can be opened from here"))
		return
	}
	st, err := os.Stat(p)
	if err != nil {
		replyError(w, 404, errors.New("this file or folder does not exist"))
		return
	}
	if err := show(filepath.Clean(p), st.IsDir()); err != nil {
		replyError(w, 500, err)
		return
	}
	reply(w, 200, map[string]bool{"opened": true})
}
