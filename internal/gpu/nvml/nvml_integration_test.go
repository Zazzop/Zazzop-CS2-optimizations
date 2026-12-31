//go:build integration

package nvml

import (
	"testing"
	"time"
)

// Read-only: compare with nvidia-smi.
func TestIntegrationRead(t *testing.T) {
	if err := Open(); err != nil {
		t.Skip(err)
	}
	defer Close()
	ds, err := Devices()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		n, _ := d.Name()
		v, id, err := d.PCI()
		load, e1 := d.Load()
		temp, e2 := d.TempC()
		clk, e3 := d.ClockMHz()
		pw, e4 := d.PowerW()
		used, total, e5 := d.Memory()
		ps, e6 := d.PState()
		lim, e7 := d.Limits()
		t.Logf("%s %04X:%04X %v load=%v %v temp=%v %v clock=%v %v power=%v %v mem=%d/%d MiB %v P%d %v limits=%v %v",
			n, v, id, err, load, e1, temp, e2, clk, e3, pw, e4, used>>20, total>>20, e5, ps, e6, lim, e7)
		start := time.Now()
		for range 100 {
			d.Load()
			d.TempC()
			d.ClockMHz()
			d.PowerW()
			d.Memory()
		}
		t.Logf("one sample: %v", time.Since(start)/100)
	}
}
