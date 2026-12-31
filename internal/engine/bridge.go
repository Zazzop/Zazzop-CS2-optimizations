package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

const answerMark = "cs2opt-answer:"

// How long a call may take. A read asks WMI a lot, which is slow on some PCs.
const (
	limitRead   = 10 * time.Minute
	limitChange = time.Hour
)

// Request is one call of the engine (engine/src/Core/Bridge.ps1).
type Request struct {
	Call      string         `json:"call"`
	ID        string         `json:"id"`
	BackupDir string         `json:"backupDir"`
	StopFile  string         `json:"stopFile,omitempty"`
	Profile   string         `json:"profile,omitempty"`
	Steps     []string       `json:"steps,omitempty"`
	Options   map[string]any `json:"options,omitempty"`
	Preview   *bool          `json:"preview,omitempty"`
	Ignore    []string       `json:"ignore,omitempty"`
	Show      []string       `json:"show,omitempty"`
	File      string         `json:"file,omitempty"`
}

// newCallID marks the answer of one call. Status text of the engine contains
// names from the PC (apps, tasks): without a random part, such a name could
// look like the answer.
var newCallID = func() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Call runs one request and decodes the answer into out. Status lines of the
// engine become status lines of c.UI while it runs.
func Call(c *cli.Ctx, req Request, out any) error {
	t, err := unpack(c)
	if err != nil {
		return err
	}
	defer t.Close()
	req.ID, req.BackupDir = newCallID(), BackupDir(c)
	changes := req.Preview != nil && !*req.Preview || req.Call == "restore"
	ctx, limit := context.Context(c), limitRead
	if changes {
		// A change is never cut off in the middle. Cancelling creates the stop
		// file instead, and the engine stops before the next change.
		ctx, limit = context.WithoutCancel(c), limitChange
		req.StopFile = filepath.Join(filepath.Dir(t.dir), "stop-"+req.ID)
		defer context.AfterFunc(c, func() {
			c.UI.Warn("stopping after the change that is running now")
			_ = os.WriteFile(req.StopFile, nil, 0o600)
		})()
		defer os.Remove(req.StopFile)
	}
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	w := newStatusWriter(c.UI)
	raw, err := core.RunStreaming(core.WithTimeout(ctx, limit), c.Run, w, "powershell.exe", "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-File", filepath.Join(t.dir, "src", "Bridge.ps1"), "-Request", core.EncodePS(string(body)))
	w.finish()
	if c.Err() != nil && !changes {
		return cli.ErrCancelled
	}
	return decodeAnswer(raw, err, req.ID, out)
}

// decodeAnswer finds the answer in the output of the engine.
func decodeAnswer(raw []byte, runErr error, id string, out any) error {
	mark := []byte(answerMark + id + ":")
	i := bytes.LastIndex(raw, mark)
	if i < 0 {
		if runErr != nil {
			return fmt.Errorf("the Windows engine did not finish: %w", runErr)
		}
		return errors.New("the Windows engine gave no answer")
	}
	line, _, _ := bytes.Cut(raw[i+len(mark):], []byte("\n"))
	data, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(line)))
	if err != nil {
		return fmt.Errorf("the answer of the Windows engine is damaged: %w", err)
	}
	var a struct {
		OK     bool
		Result json.RawMessage
		Error  string
		At     string
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return fmt.Errorf("the answer of the Windows engine is damaged: %w", err)
	}
	if !a.OK {
		return fmt.Errorf("the Windows engine stopped: %s", a.Error)
	}
	if err := json.Unmarshal(a.Result, out); err != nil {
		return fmt.Errorf("the answer of the Windows engine is not what this version expects: %w", err)
	}
	return nil
}

// statusWriter turns the engine's console lines into status lines.
type statusWriter struct {
	ui   *core.UI
	buf  []byte
	spin *core.Spinner
}

func newStatusWriter(ui *core.UI) *statusWriter { return &statusWriter{ui: ui} }

func (w *statusWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.line(string(w.buf[:i]))
		w.buf = w.buf[i+1:]
	}
}

func (w *statusWriter) finish() {
	if len(w.buf) > 0 {
		w.line(string(w.buf))
		w.buf = nil
	}
	w.stop()
}

func (w *statusWriter) stop() {
	if w.spin != nil {
		w.spin.Stop()
		w.spin = nil
	}
}

func (w *statusWriter) line(s string) {
	s = strings.TrimSpace(strings.ToValidUTF8(s, "?"))
	if s == "" || strings.HasPrefix(s, answerMark) {
		return
	}
	if step, ok := strings.CutPrefix(s, "== "); ok {
		w.stop()
		w.spin = w.ui.Spin(step)
		return
	}
	mark, text, _ := strings.Cut(s, " ")
	text = appWords(strings.TrimSpace(text))
	switch mark {
	case "[+]":
		w.ui.OK("%s", text)
	case "[-]", "[*]":
		w.ui.Info("%s", text)
	case "[!]":
		w.ui.Warn("%s", text)
	case "[X]":
		w.ui.Fail("%s", text)
	}
	// Everything else repeats what the result holds: planned changes, times,
	// headings of the script version.
}
