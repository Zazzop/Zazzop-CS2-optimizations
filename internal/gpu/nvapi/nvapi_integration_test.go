//go:build integration

package nvapi

import (
	"errors"
	"testing"
)

// Read-only: go test -tags integration ./internal/gpu/nvapi/
func TestIntegrationRead(t *testing.T) {
	d, err := OpenDRS()
	if errors.Is(err, ErrNoDriver) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	base, err := d.Base()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("base %+v", base)
	for _, app := range []string{"cs2.exe", `C:\Program Files (x86)\Steam\steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe`} {
		p, err := d.ForApp(app)
		t.Logf("%s -> %+v %v", app, p, err)
		if err != nil {
			continue
		}
		for _, id := range []uint32{0x1057EB71, 0x007BA09E, 0x00A879CF, 0x00CE2691, 0x10835002, 0x20C1221E, 0x00AC8497, 0x00198FFF, 0x10A879CF, 0x12345678} {
			s, err := d.Get(p, id)
			b, berr := d.Get(base, id)
			t.Logf("  %08x app %+v %v | base %+v %v", id, s, err, b, berr)
		}
	}
	for _, n := range []string{`\\.\DISPLAY1`, `\\.\DISPLAY4`, `\\.\DISPLAY9`} {
		s, err := DisplayScaling(n)
		t.Logf("scaling %s: %d %v", n, s, err)
	}
}
