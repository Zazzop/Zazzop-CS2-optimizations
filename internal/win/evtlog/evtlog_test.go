package evtlog

import (
	"strings"
	"testing"
	"time"
)

// Captured from a real PC (Windows 11, Turkish regional format); computer
// name and user SID removed.
const kernelPower = `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Kernel-Power' Guid='{331c3b3a-2005-44c2-ac5e-77220c37d6b4}'/><EventID>41</EventID><Version>10</Version><Level>1</Level><TimeCreated SystemTime='2026-12-14T13:42:01.7497412Z'/><Computer>X</Computer></System><EventData><Data Name='BugcheckCode'>0</Data><Data Name='SleepInProgress'>5</Data><Data Name='PowerButtonTimestamp'>0</Data></EventData></Event>`

const defrag = `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Defrag'/><EventID Qualifiers='0'>258</EventID><Level>0</Level><TimeCreated SystemTime='2026-12-18T12:06:09.1000087Z'/></System><EventData><Data>yeniden kırpma</Data><Data>(C:)</Data><Binary>00</Binary></EventData></Event>`

func TestParse(t *testing.T) {
	e, err := Parse(kernelPower)
	if err != nil {
		t.Fatal(err)
	}
	if e.Provider != "Microsoft-Windows-Kernel-Power" || e.ID != 41 || e.Level != 1 || e.Data["SleepInProgress"] != "5" ||
		!e.Time.Equal(time.Date(2026, 12, 14, 13, 42, 1, 749741200, time.UTC)) {
		t.Fatalf("%+v", e)
	}
	if e, err = Parse(defrag); err != nil || e.ID != 258 || len(e.Values) != 2 || e.Values[1] != "(C:)" {
		t.Fatalf("%+v %v", e, err)
	}
	for _, bad := range []string{"", "<Event>", "<Event><System><EventID>x</EventID></System></Event>"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestXPath(t *testing.T) {
	local := time.FixedZone("TRT", 3*3600)
	x, err := Query{Provider: "Display", IDs: []int{4101, 1}, MaxLevel: 3, Since: time.Date(2026, 12, 18, 1, 0, 0, 0, local)}.XPath()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Provider[@Name='Display']", "(EventID=4101 or EventID=1)", "(Level>=1 and Level<=3)", "@SystemTime>='2026-12-17T22:00:00.000Z'"} {
		if !strings.Contains(x, want) {
			t.Errorf("%s lacks %s", x, want)
		}
	}
	if x, _ := (Query{}).XPath(); x != "*" {
		t.Error(x)
	}
	if _, err := (Query{Provider: "x' or '1'='1"}).XPath(); err == nil {
		t.Error("quote accepted")
	}
}
