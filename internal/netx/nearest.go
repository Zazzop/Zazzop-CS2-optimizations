package netx

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// The nearest relay location is found once by pinging every location, then
// remembered: neither the dashboard nor a short test may repeat that scan.

const (
	sdrMaxAge     = 24 * time.Hour
	nearestMaxAge = 7 * 24 * time.Hour
)

// errNoRelayAnswer means that no relay location answered a ping.
var errNoRelayAnswer = errors.New("no Valve relay answered a ping")

// nearestChoice is Data\net\nearest.json.
type nearestChoice struct {
	POP      string    `json:"pop"`
	Place    string    `json:"place"`
	Relay    string    `json:"relay"`
	MinMs    float64   `json:"minMs"`
	Revision uint64    `json:"revision"`
	Network  string    `json:"network"`
	Chosen   time.Time `json:"chosen"`
}

func (n nearestChoice) target() (Target, bool) {
	a, err := parseAddr(n.Relay)
	return Target{Label: "pop:" + n.POP, Kind: "pop", Addr: a, POP: n.POP, Note: n.Place}, err == nil && a.Is4()
}

// networkID tells networks apart (home, work, phone) without storing an
// address: a hash of the interface and its gateway.
func networkID(rt Route) string {
	h := sha256.Sum256(fmt.Appendf(nil, "%d|%s", rt.IfIndex, rt.NextHop))
	return hex.EncodeToString(h[:4])
}

func nearestPath(c *cli.Ctx) (string, error) {
	dir, err := c.Paths.Sub("net")
	return filepath.Join(dir, "nearest.json"), err
}

// rememberedPOP returns the stored choice when it is still good for this
// network. It sends nothing.
func rememberedPOP(c *cli.Ctx) (Target, bool) {
	p, err := nearestPath(c)
	if err != nil {
		return Target{}, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return Target{}, false
	}
	var n nearestChoice
	rt, rerr := defaultRoute()
	if json.Unmarshal(b, &n) != nil || rerr != nil || n.Network != networkID(rt) || sys.Now().Sub(n.Chosen) > nearestMaxAge {
		return Target{}, false
	}
	return n.target()
}

// sdrConfig returns the cached relay list while it is younger than a day.
func sdrConfig(c *cli.Ctx) (*SDRConfig, error) {
	if cfg, src, err := loadSDRCache(c); err == nil && sys.Now().Sub(src.Fetched) < sdrMaxAge {
		return cfg, nil
	}
	cfg, _, err := loadSDR(c, true)
	return cfg, err
}

// nearestPOP returns the relay location to watch: the first preferred one of
// the configuration, else the remembered nearest one, else the result of a
// scan (one ping to each of up to two relays per location).
func nearestPOP(c *cli.Ctx) (Target, error) {
	if len(c.Cfg.PreferredPOPs) > 0 {
		cfg, err := sdrConfig(c)
		if err != nil {
			return Target{}, err
		}
		ts, err := (&targetResolver{c: c, cfg: cfg}).pop(c.Cfg.PreferredPOPs[0])
		if err != nil {
			return Target{}, fmt.Errorf("preferredPops in config.json: %w", err)
		}
		return ts[0], nil
	}
	if t, ok := rememberedPOP(c); ok {
		return t, nil
	}
	cfg, err := sdrConfig(c)
	if err != nil {
		return Target{}, err
	}
	before, _ := defaultRoute()
	scan := scanPOPs(c, cfg, false, 1)
	if err := c.Err(); err != nil {
		return Target{}, err
	}
	if len(scan) == 0 || !scan[0].OK {
		return Target{}, errNoRelayAnswer
	}
	best := scan[0]
	n := nearestChoice{POP: best.Code, Place: best.Desc, Relay: best.Relay, MinMs: round1(best.MinMs), Revision: cfg.Revision,
		Network: networkID(before), Chosen: sys.Now()}
	// Not stored when the network changed during the scan.
	if after, err := defaultRoute(); err != nil || after != before {
		t, _ := n.target()
		return t, nil
	}
	if p, err := nearestPath(c); err == nil {
		if err := core.WriteJSONFile(p, n); err != nil {
			c.Log.Warn("nearest relay not remembered", "err", err.Error())
		}
	}
	t, _ := n.target()
	return t, nil
}
