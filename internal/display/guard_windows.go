package display

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Local\ is the namespace of the Windows session: the elevated process and the
// window share it, other users do not.
const (
	keepEvent = `Local\cs2opt-display-keep`
	doneEvent = `Local\cs2opt-display-kept`
	// Full access for SYSTEM and administrators; the user at the PC may signal
	// and wait. The label lets the window, which is not elevated, do that.
	eventSDDL = `D:(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x100002;;;IU)S:(ML;;NW;;;ME)`
	ackWait   = 6 * time.Second
)

type eventGate struct{ keep, done windows.Handle }

func createEvent(name string) (windows.Handle, error) {
	sd, err := windows.SecurityDescriptorFromString(eventSDDL)
	if err != nil {
		return 0, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateEvent(sa, 1, 0, n)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		return 0, errGateBusy
	}
	return h, err
}

func openGate() (gate, error) {
	k, err := createEvent(keepEvent)
	if err != nil {
		return nil, err
	}
	d, err := createEvent(doneEvent)
	if err != nil {
		_ = windows.CloseHandle(k)
		return nil, err
	}
	return &eventGate{k, d}, nil
}

func (g *eventGate) Kept() bool {
	r, err := windows.WaitForSingleObject(g.keep, 0)
	return err == nil && r == windows.WAIT_OBJECT_0
}

func (g *eventGate) Ack() { _ = windows.SetEvent(g.done) }

func (g *eventGate) Close() {
	_ = windows.CloseHandle(g.keep)
	_ = windows.CloseHandle(g.done)
}

func openEvent(name string, access uint32) (windows.Handle, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	return windows.OpenEvent(access, false, n)
}

func signalKeep(ctx context.Context) (KeepResult, error) {
	none := KeepResult{Reason: "no display change is waiting for a confirmation (it may have gone back already)"}
	done, err := openEvent(doneEvent, windows.SYNCHRONIZE)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return none, nil
	}
	if err != nil {
		return KeepResult{}, fmt.Errorf("cannot reach the waiting display change: %w", err)
	}
	defer windows.CloseHandle(done)
	keep, err := openEvent(keepEvent, windows.EVENT_MODIFY_STATE)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return none, nil
	}
	if err != nil {
		return KeepResult{}, fmt.Errorf("cannot reach the waiting display change: %w", err)
	}
	defer windows.CloseHandle(keep)
	if err := windows.SetEvent(keep); err != nil {
		return KeepResult{}, err
	}
	for end := time.Now().Add(ackWait); time.Now().Before(end) && ctx.Err() == nil; {
		if r, err := windows.WaitForSingleObject(done, 100); err == nil && r == windows.WAIT_OBJECT_0 {
			return KeepResult{Kept: true, Reason: "the new display setting is kept"}, nil
		}
	}
	return KeepResult{Reason: "the confirmation came too late or the change could not be saved: the old setting is back"}, nil
}
