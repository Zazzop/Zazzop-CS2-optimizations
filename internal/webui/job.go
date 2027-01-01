package webui

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// State of a job.
type State string

const (
	Running   State = "running"
	Done      State = "done"
	Failed    State = "failed"
	Cancelled State = "cancelled"
)

// Job is one command started from the window.
type Job struct {
	ID       string   `json:"id"`
	Path     string   `json:"path"`
	Argv     []string `json:"argv"`
	Apply    bool     `json:"apply"`
	Elevated bool     `json:"elevated"`
	State    State    `json:"state"`
	ExitCode int      `json:"exitCode"`
	Error    string   `json:"error,omitempty"`
	// Question is what the command wanted to ask before it stopped.
	Question string          `json:"question,omitempty"`
	Result   json.RawMessage `json:"result,omitempty"`
	Log      []core.Event    `json:"log"`
	Started  time.Time       `json:"started"`
	Ended    *time.Time      `json:"ended,omitempty"`

	cancel context.CancelFunc
	yes    bool // the user answered the command's question in the window
}

// JobUpdate is sent to the window for every change of a job.
type JobUpdate struct {
	ID    string      `json:"id"`
	State State       `json:"state"`
	Event *core.Event `json:"event,omitempty"`
}

const (
	maxJobs  = 200  // finished jobs kept in memory
	maxLog   = 2000 // status lines kept per job
	maxReads = 4    // read-only commands running at the same time
)

var (
	errBusy   = errors.New("another change is still running: wait for it or cancel it")
	errNoPlan = errors.New("a change needs a finished preview with the same arguments first")
	errNoAsk  = errors.New("there is no open question of this command to answer")
)

// ownData lists commands that need --apply but change only cs2opt's own data
// folder. They go through the same preview, without administrator rights.
var ownData = map[string]bool{"data repair": true, "data restore": true}

// refusal ends the message of core.UI.Confirm when nobody can answer it. The
// text before it is the question.
const refusal = " — refusing: no console to confirm on"

// jobs runs commands and remembers their results.
type jobs struct {
	app      *cli.App
	base     *cli.Ctx
	notify   func(JobUpdate)
	elevated func(ctx context.Context, j *Job, argv []string, sink func(core.Event)) ([]byte, int, error)

	mu    sync.Mutex
	list  []*Job
	reads chan struct{}
	wg    sync.WaitGroup
}

func newJobs(app *cli.App, base *cli.Ctx, notify func(JobUpdate)) *jobs {
	return &jobs{app: app, base: base, notify: notify, elevated: runElevated, reads: make(chan struct{}, maxReads)}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// request is the body of POST /api/run.
type request struct {
	Argv []string `json:"argv"`
	// Apply performs the change. Preview must name the finished job that
	// showed the plan for exactly these arguments.
	Apply   bool   `json:"apply"`
	Preview string `json:"preview"`
	// Admin runs a command that only reads or measures with administrator
	// rights (benchmark run, rollback list, ...).
	Admin bool `json:"admin"`
	// Confirm answers "yes" to the question of a command that changes no
	// system setting (a download, a test that uses data, replacing a file).
	// It names the finished job that asked, with exactly these arguments.
	Confirm string `json:"confirm"`
}

// start checks a request and runs it in the background.
func (js *jobs) start(r request) (*Job, error) {
	opts, rest, err := cli.ParseGlobal(r.Argv)
	if err != nil {
		return nil, err
	}
	if opts != (cli.Options{}) || len(rest) != len(r.Argv) {
		return nil, fmt.Errorf("%w: global flags are set by the window, not by the caller", cli.ErrUsage)
	}
	cmd, _ := js.app.Resolve(rest)
	if cmd == nil || cmd.Hidden {
		return nil, fmt.Errorf("%w: unknown command %q", cli.ErrUsage, strings.Join(rest, " "))
	}
	if r.Apply && !cmd.Mutates && !ownData[cmd.Path] {
		return nil, fmt.Errorf("%w: %s changes nothing, there is nothing to apply", cli.ErrUsage, cmd.Path)
	}
	js.mu.Lock()
	defer js.mu.Unlock()
	if r.Apply {
		if !slices.ContainsFunc(js.list, func(j *Job) bool {
			return j.ID == r.Preview && !j.Apply && j.State == Done && slices.Equal(j.Argv, rest)
		}) {
			return nil, errNoPlan
		}
		if slices.ContainsFunc(js.list, func(j *Job) bool { return j.Apply && j.State == Running }) {
			return nil, errBusy
		}
	}
	if r.Confirm != "" && (r.Apply || !slices.ContainsFunc(js.list, func(j *Job) bool {
		return j.ID == r.Confirm && !j.Apply && j.State != Running && j.Question != "" && slices.Equal(j.Argv, rest)
	})) {
		return nil, errNoAsk
	}
	ctx, cancel := context.WithCancel(js.base.Context)
	j := &Job{ID: newID(), Path: cmd.Path, Argv: rest, Apply: r.Apply, State: Running, Started: time.Now(), Log: []core.Event{},
		Elevated: ((r.Apply && !ownData[cmd.Path]) || r.Admin) && !js.base.Elevated, cancel: cancel, yes: r.Apply || r.Confirm != ""}
	js.list = append(js.list, j)
	for i := 0; len(js.list) > maxJobs && i < len(js.list); {
		if js.list[i].State != Running {
			js.list = slices.Delete(js.list, i, i+1)
			continue
		}
		i++
	}
	js.wg.Add(1)
	go js.run(ctx, j)
	return j.copy(), nil
}

func (js *jobs) run(ctx context.Context, j *Job) {
	defer js.wg.Done()
	defer j.cancel()
	sink := func(e core.Event) { js.log(j, e) }
	var out []byte
	var code int
	var err error
	opts := cli.Options{JSON: true, NoColor: true, Apply: j.Apply, Yes: j.yes}
	switch {
	case j.Elevated:
		argv := append(append([]string{}, j.Argv...), "--json")
		if j.Apply {
			argv = append(argv, "--apply")
		}
		if j.yes {
			argv = append(argv, "--yes")
		}
		out, code, err = js.elevated(ctx, j, argv, sink)
	default:
		if !j.Apply && !answers[j.Path] {
			select {
			case js.reads <- struct{}{}:
				defer func() { <-js.reads }()
			case <-ctx.Done():
			}
		}
		out, code = Execute(ctx, js.app, js.base, opts, j.Argv, sink)
	}
	js.finish(ctx, j, out, code, err)
}

// answers are commands that a waiting change listens for, with a countdown.
// They never queue behind long measurements.
var answers = map[string]bool{"display scaling keep": true, "display mode keep": true}

// Execute runs one command in this process with captured output.
func Execute(ctx context.Context, app *cli.App, base *cli.Ctx, opts cli.Options, argv []string, sink func(core.Event)) ([]byte, int) {
	if ctx.Err() != nil {
		return nil, cli.ExitCancelled
	}
	var buf bytes.Buffer
	ui := &core.UI{Out: &buf, Err: io.Discard, In: noInput(), NoColor: true, JSON: true, Sink: sink}
	code := app.Execute(base.Fork(ctx, ui, opts, argv), argv)
	return buf.Bytes(), code
}

func (js *jobs) log(j *Job, e core.Event) {
	js.mu.Lock()
	if q, _, ok := strings.Cut(e.Text, refusal); ok && e.Kind == "warn" {
		j.Question = q
	}
	n := len(j.Log)
	switch {
	case e.Kind == "data": // only forwarded: the result holds the samples
	case e.Kind == "progress" && n > 0 && j.Log[n-1].Kind == "progress" && j.Log[n-1].Text == e.Text:
		j.Log[n-1] = e
	case n < maxLog:
		j.Log = append(j.Log, e)
	}
	js.mu.Unlock()
	js.notify(JobUpdate{ID: j.ID, State: Running, Event: &e})
}

func (js *jobs) finish(ctx context.Context, j *Job, out []byte, code int, err error) {
	js.mu.Lock()
	now := time.Now()
	j.Ended, j.ExitCode = &now, code
	if out = bytes.TrimSpace(out); json.Valid(out) {
		j.Result = out
	}
	switch {
	case err == nil && code == cli.ExitOK:
		j.State = Done
	case errors.Is(err, core.ErrDeclined) || code == cli.ExitCancelled || ctx.Err() != nil:
		j.State = Cancelled
	default:
		j.State = Failed
	}
	if j.State != Done {
		j.Error = failureText(j, err)
	}
	u := JobUpdate{ID: j.ID, State: j.State}
	js.mu.Unlock()
	js.notify(u)
}

// failureText prefers the command's own error document.
func failureText(j *Job, err error) string {
	if err != nil {
		return err.Error()
	}
	var doc struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(j.Result, &doc) == nil && doc.Error.Message != "" {
		return doc.Error.Message
	}
	for i := len(j.Log) - 1; i >= 0; i-- {
		if j.Log[i].Kind == "fail" {
			return j.Log[i].Text
		}
	}
	return fmt.Sprintf("ended with exit code %d", j.ExitCode)
}

func (j *Job) copy() *Job {
	c := *j
	c.Log = slices.Clone(j.Log)
	return &c
}

func (js *jobs) get(id string) *Job {
	js.mu.Lock()
	defer js.mu.Unlock()
	for _, j := range js.list {
		if j.ID == id {
			return j.copy()
		}
	}
	return nil
}

// all lists the jobs newest first, without results and logs.
func (js *jobs) all() []*Job {
	js.mu.Lock()
	defer js.mu.Unlock()
	out := make([]*Job, 0, len(js.list))
	for i := len(js.list) - 1; i >= 0; i-- {
		c := *js.list[i]
		c.Result, c.Log = nil, []core.Event{}
		out = append(out, &c)
	}
	return out
}

func (js *jobs) stop(id string) bool {
	js.mu.Lock()
	defer js.mu.Unlock()
	for _, j := range js.list {
		if j.ID == id && j.State == Running {
			j.cancel()
			return true
		}
	}
	return false
}

func (js *jobs) busy() bool {
	js.mu.Lock()
	defer js.mu.Unlock()
	return slices.ContainsFunc(js.list, func(j *Job) bool { return j.State == Running })
}
