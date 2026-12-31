//go:build integration

package display

import "testing"

// Read-only: SDC_VALIDATE and CDS_TEST change nothing.
func TestIntegrationValidateScaling(t *testing.T) {
	ps, err := winAPI{}.Paths()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		t.Logf("%+v", p)
		for _, s := range []Scaling{1, 2, 3, 4, 5, 128} {
			t.Logf("  scaling %d: %v", s, winAPI{}.SetScaling(p.MonitorPath, s, Validate))
		}
		t.Logf("  1024x768: %v", winAPI{}.SetMode(p.Device, Mode{Width: 1024, Height: 768, RefreshHz: 60, BitsPerPixel: 32}, Validate))
		t.Logf("  1023x768: %v", winAPI{}.SetMode(p.Device, Mode{Width: 1023, Height: 768, RefreshHz: 60, BitsPerPixel: 32}, Validate))
	}
}
