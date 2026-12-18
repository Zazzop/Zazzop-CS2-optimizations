//go:build integration

package evtlog

import (
	"testing"
	"time"
)

// Read-only: queries the real System log.
func TestReadReal(t *testing.T) {
	since := time.Now().AddDate(0, 0, -180)
	for _, q := range []Query{
		{Log: "System", Provider: "Microsoft-Windows-Kernel-Power", IDs: []int{41}, Since: since},
		{Log: "System", Provider: "Microsoft-Windows-WHEA-Logger", MaxLevel: 3, Since: since},
		{Log: "System", Provider: "Display", IDs: []int{4101}, Since: since},
		{Log: "System", Provider: "Microsoft-Windows-Kernel-General", Since: since, Max: 40},
	} {
		t0 := time.Now()
		es, err := Read(q)
		if err != nil {
			t.Fatalf("%+v: %v", q, err)
		}
		t.Logf("%s: %d events in %v", q.Provider, len(es), time.Since(t0))
		for i, e := range es {
			if e.Provider != q.Provider || e.Time.Before(since) {
				t.Fatalf("unexpected event %+v", e)
			}
			if i > 0 && e.Time.After(es[i-1].Time) {
				t.Fatal("not newest first")
			}
		}
	}
	if _, err := Read(Query{Log: "No-Such-Log/x"}); err == nil {
		t.Fatal("missing log must be an error")
	}
}
