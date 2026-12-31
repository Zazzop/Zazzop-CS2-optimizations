// Package live samples the state of the PC for the dashboard: read-only, no
// administrator rights, no kernel driver.
//
// A field that cannot be read is nil. The front end shows "not available"
// and the reason from Notes; it never shows a made-up number.
package live

import (
	"context"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// Snapshot is one sample.
type Snapshot struct {
	Time time.Time `json:"time"`
	CPU  CPU       `json:"cpu"`
	RAM  RAM       `json:"ram"`
	GPU  GPU       `json:"gpu"`
	Net  Net       `json:"net"`
	Game Game      `json:"game"`
	// Notes explains missing values: field name -> reason.
	Notes map[string]string `json:"notes,omitempty"`
}

// CPU load and clock.
type CPU struct {
	LoadPct *float64 `json:"loadPct"`
	MHz     *float64 `json:"mhz"`
	TempC   *float64 `json:"tempC"` // always nil today: needs a kernel driver
}

// RAM usage of the whole PC.
type RAM struct {
	UsedMB  *float64 `json:"usedMb"`
	TotalMB *float64 `json:"totalMb"`
}

// GPU is the graphics card that drives the game.
type GPU struct {
	Name        string   `json:"name,omitempty"`
	LoadPct     *float64 `json:"loadPct"`
	TempC       *float64 `json:"tempC"`
	ClockMHz    *float64 `json:"clockMhz"`
	PowerW      *float64 `json:"powerW"`
	VRAMUsedMB  *float64 `json:"vramUsedMb"`
	VRAMTotalMB *float64 `json:"vramTotalMb"`
	// Limits says what holds the clock down right now (power, heat). Source
	// names the interface the values come from.
	Limits []string `json:"limits,omitempty"`
	Source string   `json:"source,omitempty"`
}

// Net is the connection to the gateway and to the nearest Valve relay.
type Net struct {
	GatewayMs *float64 `json:"gatewayMs"`
	RelayMs   *float64 `json:"relayMs"`
	RelayPOP  string   `json:"relayPop,omitempty"`
	LossPct   *float64 `json:"lossPct"` // of the last 60 relay probes
	RxMbps    *float64 `json:"rxMbps"`
	TxMbps    *float64 `json:"txMbps"`
}

// Game is what is known about CS2 without touching its process.
type Game struct {
	Running bool     `json:"running"`
	FPS     *float64 `json:"fps"` // only while a benchmark records
	// From Game State Integration, when it is installed and CS2 sends data.
	GSI   bool   `json:"gsi"`
	Map   string `json:"map,omitempty"`
	Phase string `json:"phase,omitempty"`
	Score string `json:"score,omitempty"`
}

// Source fills one part of the snapshot. Run is called in its own goroutine
// and calls update whenever it has new values, until ctx ends.
type Source struct {
	Name string
	Run  func(ctx context.Context, c *cli.Ctx, update func(func(*Snapshot)))
}

var sources []Source

// Register adds a source (call from init()).
func Register(s Source) { sources = append(sources, s) }

// Run sends a snapshot every interval until ctx ends. The sources run only
// while wanted returns true: a closed or hidden dashboard costs nothing, and
// nothing samples in the background while the player is in a match.
func Run(ctx context.Context, c *cli.Ctx, interval time.Duration, wanted func() bool, send func(Snapshot)) {
	for ctx.Err() == nil {
		if wanted() {
			runWhile(ctx, c, interval, wanted, send)
		}
		select {
		case <-ctx.Done():
		case <-time.After(interval):
		}
	}
}

func runWhile(parent context.Context, c *cli.Ctx, interval time.Duration, wanted func() bool, send func(Snapshot)) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var mu sync.Mutex
	cur := Snapshot{Notes: map[string]string{}}
	update := func(f func(*Snapshot)) {
		mu.Lock()
		defer mu.Unlock()
		f(&cur)
	}
	for _, s := range sources {
		go func() {
			defer func() {
				if r := recover(); r != nil {
					c.Log.Error("live source", "name", s.Name, "panic", r)
					update(func(sn *Snapshot) { sn.Notes[s.Name] = "stopped after an internal error" })
				}
			}()
			s.Run(ctx, c, update)
		}()
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if !wanted() {
				return
			}
			mu.Lock()
			out := cur
			out.Time = time.Now()
			out.Notes = make(map[string]string, len(cur.Notes))
			for k, v := range cur.Notes {
				out.Notes[k] = v
			}
			mu.Unlock()
			send(out)
		}
	}
}

// F returns a pointer to v, for the optional fields.
func F(v float64) *float64 { return &v }
