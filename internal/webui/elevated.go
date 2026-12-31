package webui

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// The window never runs with administrator rights. For one command that needs
// them, Windows shows its own prompt and starts a second, hidden cs2opt that
// runs exactly this command and reports back over a loopback connection.
//
// The elevated process takes its command only from its command line, which the
// administrator prompt can show. The connection carries output one way and a
// single word ("cancel") the other way, so nothing that reaches the
// connection can make the elevated process do something else.

// message is one line from the elevated process.
type message struct {
	Token string          `json:"token,omitempty"` // first line only
	Event *core.Event     `json:"event,omitempty"`
	Out   json.RawMessage `json:"out,omitempty"`
	Exit  *int            `json:"exit,omitempty"`
}

const maxLine = 64 << 20

// startElevated is swapped in tests.
var startElevated = core.StartElevated

func runElevated(ctx context.Context, _ *Job, argv []string, sink func(core.Event)) ([]byte, int, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, cli.ExitError, err
	}
	defer l.Close()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, cli.ExitError, err
	}
	token := hex.EncodeToString(b)
	sink(core.Event{Kind: "step", Text: "Waiting for the Windows administrator prompt"})
	h, err := startElevated(append([]string{"elevated-run", "--connect", l.Addr().String(), "--token", token, "--"}, argv...))
	if err != nil {
		return nil, cli.ExitCancelled, err
	}
	if h != 0 {
		defer windows.CloseHandle(h)
		go func() { // do not wait for a connection from a process that is gone
			_, _ = windows.WaitForSingleObject(h, windows.INFINITE)
			time.Sleep(2 * time.Second)
			l.Close()
		}()
	}
	return receive(ctx, l, token, sink)
}

// receive accepts the elevated process and reads its messages.
func receive(ctx context.Context, l net.Listener, token string, sink func(core.Event)) ([]byte, int, error) {
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer stop()
	for {
		conn, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil, cli.ExitCancelled, ctx.Err()
			}
			return nil, cli.ExitError, errors.New("the administrator process ended without an answer (see the log folder)")
		}
		sc := bufio.NewScanner(conn)
		sc.Buffer(make([]byte, 64<<10), maxLine)
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		var hello message
		if !sc.Scan() || json.Unmarshal(sc.Bytes(), &hello) != nil || subtle.ConstantTimeCompare([]byte(hello.Token), []byte(token)) != 1 {
			conn.Close() // some other local program
			continue
		}
		_ = conn.SetReadDeadline(time.Time{})
		stop()
		defer conn.Close()
		stopCancel := context.AfterFunc(ctx, func() { _, _ = conn.Write([]byte("cancel\n")) })
		defer stopCancel()
		var out []byte
		for sc.Scan() {
			var m message
			if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
				return out, cli.ExitError, fmt.Errorf("unreadable answer from the administrator process: %w", err)
			}
			switch {
			case m.Event != nil:
				sink(*m.Event)
			case m.Out != nil:
				out = m.Out
			case m.Exit != nil:
				return out, *m.Exit, nil
			}
		}
		return out, cli.ExitError, errors.New("the administrator process stopped before it finished. Open Restore & Recovery to see what was recorded")
	}
}

// elevatedCommand is the other side: it runs one command and reports back.
func elevatedCommand(app *cli.App) *cli.Command {
	return &cli.Command{Path: "elevated-run", Summary: "internal: runs one command for the app window", Hidden: true,
		Run: func(c *cli.Ctx, args []string) error { return serveElevated(c, app, args) }}
}

func serveElevated(c *cli.Ctx, app *cli.App, args []string) error {
	fs := c.Flags("elevated-run", "")
	addr := fs.String("connect", "", "")
	token := fs.String("token", "", "")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return err
	} else if err != nil {
		return fmt.Errorf("%w: %v", cli.ErrUsage, err)
	}
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || host != "127.0.0.1" {
		return fmt.Errorf("%w: only a loopback address is accepted", cli.ErrUsage)
	}
	conn, err := net.DialTimeout("tcp4", *addr, 10*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	var mu sync.Mutex
	send := func(m message) {
		b, err := json.Marshal(m)
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		// A closed window must not stop a change halfway: errors are ignored.
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, _ = conn.Write(append(b, '\n'))
	}
	send(message{Token: *token})

	ctx, cancel := context.WithCancel(c.Context)
	defer cancel()
	opts, rest, err := cli.ParseGlobal(fs.Args())
	if err != nil {
		return err
	}
	if cmd, _ := app.Resolve(rest); cmd == nil || cmd.Hidden {
		return fmt.Errorf("%w: unknown command", cli.ErrUsage)
	}
	go func() {
		r := bufio.NewReader(conn)
		for {
			line, err := r.ReadString('\n')
			if strings.TrimSpace(line) == "cancel" || (err != nil && !opts.Apply) {
				cancel() // a measurement for a closed window is pointless; a change is finished
				return
			}
			if err != nil {
				return
			}
		}
	}()
	out, code := Execute(ctx, app, c, opts, rest, func(e core.Event) { send(message{Event: &e}) })
	if json.Valid(out) {
		var compact json.RawMessage = out
		send(message{Out: compact})
	}
	send(message{Exit: &code})
	return nil
}
