package cs2

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/vdf"
)

// Game State Integration (GSI) is Valve's official, read-only telemetry
// channel: CS2 POSTs JSON snapshots to a local HTTP endpoint declared in
// game\csgo\cfg\gamestate_integration_*.cfg. It cannot influence gameplay.
// Reference: https://developer.valvesoftware.com/wiki/Counter-Strike:_Global_Offensive_Game_State_Integration

const gsiFileName = "gamestate_integration_cs2opt.cfg"

// GSIConfig builds the KeyValues config. Only data a player legitimately
// receives is requested (no allplayers_* which is spectator/GOTV only).
func GSIConfig(port int, token string) string {
	root := &vdf.Node{IsObject: true}
	n := root.Ensure("cs2opt Game State Integration")
	n.Set("uri", fmt.Sprintf("http://127.0.0.1:%d/gsi", port))
	n.Set("timeout", "5.0")
	n.Set("buffer", "0.1")
	n.Set("throttle", "0.5")
	n.Set("heartbeat", "10.0")
	n.Ensure("auth").Set("token", token)
	d := n.Ensure("data")
	for _, k := range []string{"provider", "map", "round", "player_id", "player_state", "player_weapons", "player_match_stats", "phase_countdowns"} {
		d.Set(k, "1")
	}
	return "// Written by cs2opt. Read-only telemetry; delete this file to disable.\n" + vdf.Marshal(root)
}

// GSIPayload is the subset of the GSI JSON we interpret.
type GSIPayload struct {
	Provider *struct {
		Name      string `json:"name"`
		AppID     int    `json:"appid"`
		Version   int    `json:"version"`
		SteamID   string `json:"steamid"`
		Timestamp int64  `json:"timestamp"`
	} `json:"provider"`
	Map *struct {
		Mode   string `json:"mode"`
		Name   string `json:"name"`
		Phase  string `json:"phase"`
		Round  int    `json:"round"`
		TeamCT struct {
			Score int `json:"score"`
		} `json:"team_ct"`
		TeamT struct {
			Score int `json:"score"`
		} `json:"team_t"`
	} `json:"map"`
	Round *struct {
		Phase   string `json:"phase"`
		Bomb    string `json:"bomb"`
		WinTeam string `json:"win_team"`
	} `json:"round"`
	Player *struct {
		SteamID  string `json:"steamid"`
		Name     string `json:"name"`
		Team     string `json:"team"`
		Activity string `json:"activity"`
		State    *struct {
			Health      int  `json:"health"`
			Armor       int  `json:"armor"`
			Helmet      bool `json:"helmet"`
			Flashed     int  `json:"flashed"`
			Money       int  `json:"money"`
			RoundKills  int  `json:"round_kills"`
			RoundKillHS int  `json:"round_killhs"`
			EquipValue  int  `json:"equip_value"`
		} `json:"state"`
		MatchStats *struct {
			Kills   int `json:"kills"`
			Assists int `json:"assists"`
			Deaths  int `json:"deaths"`
			MVPs    int `json:"mvps"`
			Score   int `json:"score"`
		} `json:"match_stats"`
	} `json:"player"`
	Auth *struct {
		Token string `json:"token"`
	} `json:"auth"`
}

// GSIEvent is a derived, human-meaningful state change.
type GSIEvent struct {
	Time   time.Time `json:"time"`
	Type   string    `json:"type"`
	Detail string    `json:"detail"`
}

// GSITracker derives events from consecutive snapshots.
type GSITracker struct {
	mu                       sync.Mutex
	mapName, mapPhase, round string
	bomb, activity           string
	health                   int
	kills, deaths            int
	seen                     bool
}

// Update returns the events implied by a new snapshot.
func (t *GSITracker) Update(p GSIPayload, now time.Time) []GSIEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	var ev []GSIEvent
	add := func(typ, f string, a ...any) { ev = append(ev, GSIEvent{now, typ, fmt.Sprintf(f, a...)}) }
	if p.Map != nil {
		if p.Map.Name != t.mapName {
			add("map", "map %s (%s)", p.Map.Name, p.Map.Mode)
			t.mapName = p.Map.Name
		}
		if p.Map.Phase != t.mapPhase {
			add("match", "match phase %s → %s (CT %d : %d T)", orDash(t.mapPhase), p.Map.Phase, p.Map.TeamCT.Score, p.Map.TeamT.Score)
			t.mapPhase = p.Map.Phase
		}
	}
	if p.Round != nil {
		if p.Round.Phase != t.round {
			msg := fmt.Sprintf("round phase %s → %s", orDash(t.round), p.Round.Phase)
			if p.Round.Phase == "over" && p.Round.WinTeam != "" {
				msg += " (winner " + p.Round.WinTeam + ")"
			}
			add("round", "%s", msg)
			t.round = p.Round.Phase
		}
		if p.Round.Bomb != t.bomb {
			if p.Round.Bomb != "" {
				add("bomb", "bomb %s", p.Round.Bomb)
			}
			t.bomb = p.Round.Bomb
		}
	}
	if p.Player != nil {
		if p.Player.Activity != t.activity {
			add("player", "activity %s → %s", orDash(t.activity), p.Player.Activity)
			t.activity = p.Player.Activity
		}
		if s := p.Player.State; s != nil {
			if t.seen && s.Health == 0 && t.health > 0 {
				add("player", "you died (round kills %d)", s.RoundKills)
			}
			t.health = s.Health
		}
		if m := p.Player.MatchStats; m != nil {
			if t.seen && (m.Kills != t.kills || m.Deaths != t.deaths) {
				add("stats", "K/A/D %d/%d/%d  MVP %d", m.Kills, m.Assists, m.Deaths, m.MVPs)
			}
			t.kills, t.deaths = m.Kills, m.Deaths
		}
	}
	t.seen = true
	return ev
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// GSIHandler validates the auth token and feeds the tracker. Only loopback
// clients are accepted.
func GSIHandler(token string, tr *GSITracker, sink func(raw []byte, p GSIPayload, ev []GSIEvent)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "read error", http.StatusBadRequest)
			return
		}
		var p GSIPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if p.Auth == nil || subtle.ConstantTimeCompare([]byte(p.Auth.Token), []byte(token)) != 1 {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		ev := tr.Update(p, time.Now())
		if sink != nil {
			sink(raw, p, ev)
		}
		w.WriteHeader(http.StatusOK)
	})
}

// gsiToken returns the persistent token stored in Data\gsi\token, creating it.
func gsiToken(c *cli.Ctx) (string, error) {
	dir, err := c.Paths.Sub("gsi")
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, "token")
	if b, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(b))) >= 16 {
		return strings.TrimSpace(string(b)), nil
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(buf)
	return tok, os.WriteFile(p, []byte(tok), 0o600)
}
