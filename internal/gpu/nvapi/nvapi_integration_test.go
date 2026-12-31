//go:build integration

package nvapi

import (
	"errors"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// NvAPI_DRS_EnumSettings, only needed to compare the structure with a real
// driver: an array of settings shows a wrong size at once.
const fnDRSEnumSettings = 0xae3039da

// Read-only: go test -tags integration -v ./internal/gpu/nvapi/
func TestIntegrationRead(t *testing.T) {
	d, err := OpenDRS()
	if errors.Is(err, ErrNoDriver) || errors.Is(err, StatusNoDevice) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p, err := d.ForApp("cs2.exe")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", p)
	n := uint32(p.Settings)
	all := make([]drsSetting, n+1)
	for i := range all {
		all[i].Version = version(unsafe.Sizeof(drsSetting{}), 1)
	}
	if err := call(fnDRSEnumSettings, d.h, p.h, 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&all[0]))); err != nil {
		t.Fatal(err)
	}
	for _, s := range all[:n] {
		t.Logf("%08X type %d location %d predefined now %d valid %d value %X (NVIDIA: %X) %s", s.ID, s.Type, s.Location, s.IsCurrentPredefined, s.IsPredefinedValid,
			s.Current.DWord, s.Predefined.DWord, windows.UTF16ToString(s.Name[:]))
		if s.Type != 0 {
			continue
		}
		if g, err := d.Get(p, s.ID); err != nil || g.Value != s.Current.DWord || g.From != Location(s.Location) || g.UserSet != (s.IsCurrentPredefined == 0) {
			t.Errorf("Get disagrees with the list: %+v %v", g, err)
		}
	}
	if _, err := d.Get(p, 0x12345678); !errors.Is(err, StatusSettingNotFound) {
		t.Errorf("unknown setting: %v", err)
	}
	if _, err := d.ByName("no such profile"); !errors.Is(err, StatusProfileNotFound) {
		t.Errorf("unknown profile: %v", err)
	}
}
