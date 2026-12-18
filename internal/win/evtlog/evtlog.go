// Package evtlog reads Windows event logs through wevtapi.dll. Events are
// selected by provider name, ID and level and decoded from their XML, so
// nothing depends on the display language: message texts are never rendered.
// The computer name and user SID of an event are not decoded at all.
package evtlog

import (
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Event is one decoded event.
type Event struct {
	Provider string
	ID       int
	Level    int // 1 critical, 2 error, 3 warning, 4/0 information
	Time     time.Time
	Data     map[string]string // named EventData values
	Values   []string          // unnamed EventData values, in order
}

// Query selects events of one log.
type Query struct {
	Log      string
	Provider string
	IDs      []int // empty = any
	MaxLevel int   // 0 = any; 3 = critical, error and warning
	Since    time.Time
	Max      int // newest events to return
}

// Reader runs a query, newest event first. No match is an empty result.
type Reader func(q Query) ([]Event, error)

// Read is the real implementation (swapped by tests).
var Read Reader = read

// ErrAccess means the log needs administrator rights.
var ErrAccess = errors.New("reading this event log needs administrator rights")

// XPath builds the selector. Provider names come from constants in this
// program; a name with a quote is refused instead of escaped.
func (q Query) XPath() (string, error) {
	if strings.ContainsAny(q.Provider, `'"[]`) {
		return "", fmt.Errorf("invalid provider name %q", q.Provider)
	}
	var c []string
	if q.Provider != "" {
		c = append(c, "Provider[@Name='"+q.Provider+"']")
	}
	if len(q.IDs) > 0 {
		var ids []string
		for _, id := range q.IDs {
			ids = append(ids, "EventID="+strconv.Itoa(id))
		}
		c = append(c, "("+strings.Join(ids, " or ")+")")
	}
	if q.MaxLevel > 0 {
		c = append(c, fmt.Sprintf("(Level>=1 and Level<=%d)", q.MaxLevel))
	}
	if !q.Since.IsZero() {
		c = append(c, "TimeCreated[@SystemTime>='"+q.Since.UTC().Format("2006-01-02T15:04:05.000Z")+"']")
	}
	if len(c) == 0 {
		return "*", nil
	}
	return "*[System[" + strings.Join(c, " and ") + "]]", nil
}

type xmlEvent struct {
	System struct {
		Provider struct {
			Name string `xml:"Name,attr"`
		} `xml:"Provider"`
		EventID     string `xml:"EventID"`
		Level       int    `xml:"Level"`
		TimeCreated struct {
			SystemTime string `xml:"SystemTime,attr"`
		} `xml:"TimeCreated"`
	} `xml:"System"`
	Data []struct {
		Name string `xml:"Name,attr"`
		Text string `xml:",chardata"`
	} `xml:"EventData>Data"`
}

// Parse decodes one event's XML.
func Parse(s string) (Event, error) {
	var x xmlEvent
	if err := xml.Unmarshal([]byte(s), &x); err != nil {
		return Event{}, err
	}
	e := Event{Provider: x.System.Provider.Name, Level: x.System.Level, Data: map[string]string{}}
	var err error
	if e.ID, err = strconv.Atoi(strings.TrimSpace(x.System.EventID)); err != nil {
		return Event{}, fmt.Errorf("event ID: %w", err)
	}
	if e.Time, err = time.Parse(time.RFC3339Nano, x.System.TimeCreated.SystemTime); err != nil {
		return Event{}, fmt.Errorf("event time: %w", err)
	}
	for _, d := range x.Data {
		if d.Name != "" {
			e.Data[d.Name] = strings.TrimSpace(d.Text)
		} else {
			e.Values = append(e.Values, strings.TrimSpace(d.Text))
		}
	}
	return e, nil
}
