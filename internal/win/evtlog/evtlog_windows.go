//go:build windows

package evtlog

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modWevtapi    = windows.NewLazySystemDLL("wevtapi.dll")
	procEvtQuery  = modWevtapi.NewProc("EvtQuery")
	procEvtNext   = modWevtapi.NewProc("EvtNext")
	procEvtRender = modWevtapi.NewProc("EvtRender")
	procEvtClose  = modWevtapi.NewProc("EvtClose")
)

const (
	evtQueryChannelPath      = 0x1
	evtQueryReverseDirection = 0x200
	evtRenderEventXML        = 1
	evtNextTimeoutMs         = 10000
)

func read(q Query) ([]Event, error) {
	if err := procEvtQuery.Find(); err != nil {
		return nil, err
	}
	xp, err := q.XPath()
	if err != nil {
		return nil, err
	}
	logName, err := windows.UTF16PtrFromString(q.Log)
	if err != nil {
		return nil, err
	}
	sel, err := windows.UTF16PtrFromString(xp)
	if err != nil {
		return nil, err
	}
	h, _, e := procEvtQuery.Call(0, uintptr(unsafe.Pointer(logName)), uintptr(unsafe.Pointer(sel)), evtQueryChannelPath|evtQueryReverseDirection)
	if h == 0 {
		if errors.Is(e, windows.ERROR_ACCESS_DENIED) {
			return nil, ErrAccess
		}
		return nil, fmt.Errorf("event log %s: %w", q.Log, e)
	}
	defer procEvtClose.Call(h)
	limit := q.Max
	if limit <= 0 {
		limit = 200
	}
	var out []Event
	for len(out) < limit {
		var evs [16]uintptr
		var n uint32
		r, _, e := procEvtNext.Call(h, uintptr(min(len(evs), limit-len(out))), uintptr(unsafe.Pointer(&evs[0])), evtNextTimeoutMs, 0, uintptr(unsafe.Pointer(&n)))
		if r == 0 {
			if errors.Is(e, windows.ERROR_NO_MORE_ITEMS) {
				break
			}
			return out, fmt.Errorf("event log %s: %w", q.Log, e)
		}
		for _, ev := range evs[:n] {
			s, err := renderXML(ev)
			procEvtClose.Call(ev)
			if err != nil {
				continue
			}
			if x, err := Parse(s); err == nil {
				out = append(out, x)
			}
		}
	}
	return out, nil
}

func renderXML(ev uintptr) (string, error) {
	buf := make([]uint16, 4096)
	for range 2 {
		var used, props uint32
		r, _, e := procEvtRender.Call(0, ev, evtRenderEventXML, uintptr(len(buf)*2), uintptr(unsafe.Pointer(&buf[0])),
			uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
		if r != 0 {
			return windows.UTF16ToString(buf[:used/2]), nil
		}
		if !errors.Is(e, windows.ERROR_INSUFFICIENT_BUFFER) {
			return "", e
		}
		buf = make([]uint16, used/2+1)
	}
	return "", windows.ERROR_INSUFFICIENT_BUFFER
}
