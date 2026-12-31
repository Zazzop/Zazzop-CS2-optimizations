package gpu

import (
	"errors"
	"math"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

func TestPickRenderGPU(t *testing.T) {
	igpu := hw.GPU{Name: "Intel UHD", Vendor: hw.VendorIntel, Integrated: true, VRAMBytes: 128 << 20}
	small := hw.GPU{Name: "small", Vendor: hw.VendorNVIDIA, VRAMBytes: 4 << 30}
	big := hw.GPU{Name: "big", Vendor: hw.VendorAMD, VRAMBytes: 16 << 30}
	for _, x := range []struct {
		gs   []hw.GPU
		pref string
		want string
	}{
		{[]hw.GPU{igpu, small}, "", "small"},
		{[]hw.GPU{small, igpu}, "high-performance", "small"},
		{[]hw.GPU{small, igpu}, "power", "Intel UHD"},
		{[]hw.GPU{igpu}, "", "Intel UHD"},
		{[]hw.GPU{small, big}, "power", "big"}, // no integrated GPU to prefer
	} {
		if got := pickRenderGPU(x.gs, x.pref).Name; got != x.want {
			t.Errorf("pref %q: got %s, want %s", x.pref, got, x.want)
		}
	}
}

func TestAdapterCounters(t *testing.T) {
	l := hw.LUID{Low: 0x1b8a3}
	const own, other = "luid_0x00000000_0x0001B8A3_phys_0", "luid_0x00000000_0x0001AAA0_phys_0"
	s := map[string]float64{
		gpuEngineCounter + "|pid_10_" + own + "_eng_0_engtype_3D":   40,
		gpuEngineCounter + "|pid_11_" + own + "_eng_0_engtype_3D":   15,
		gpuEngineCounter + "|pid_10_" + own + "_eng_9_engtype_3D":   20,
		gpuEngineCounter + "|pid_10_" + other + "_eng_0_engtype_3D": 99,
		gpuMemoryCounter + "|" + own:                                1 << 30,
		gpuMemoryCounter + "|" + other:                              5 << 30,
	}
	load, used, seen := adapterCounters(s, l)
	if !seen || load != 55 || used != 1<<30 {
		t.Errorf("load %v used %v seen %v", load, used, seen)
	}
	if _, _, seen := adapterCounters(s, hw.LUID{Low: 1}); seen {
		t.Error("unknown adapter reported as seen")
	}
	delete(s, gpuMemoryCounter+"|"+own)
	if _, used, _ := adapterCounters(s, l); !math.IsNaN(used) {
		t.Errorf("no memory counter must not read as %v", used)
	}
}

type fakeSensors struct{ v hw.GPUSensors }

func (f fakeSensors) Sensors() (hw.GPUSensors, error) { return f.v, nil }
func (fakeSensors) Close()                            {}

func TestWindowsReader(t *testing.T) {
	l := hw.LUID{Low: 0x10}
	inst := "luid_0x00000000_0x00000010_phys_0"
	defer func(o func([]string) (hw.Counters, error), s func(hw.LUID) (sensorReader, error)) {
		hw.OpenCounters, openSensors = o, s
	}(hw.OpenCounters, openSensors)
	hw.OpenCounters = func([]string) (hw.Counters, error) {
		return &hw.FakeCounters{Samples: []map[string]float64{{
			gpuEngineCounter + "|pid_1_" + inst + "_eng_0_engtype_3D": 63, gpuMemoryCounter + "|" + inst: 2 << 30}}}, nil
	}
	openSensors = func(hw.LUID) (sensorReader, error) {
		return fakeSensors{hw.GPUSensors{ClockMHz: 2400, TempC: 61.5}}, nil
	}
	r, err := openWindows(&hw.GPU{Vendor: hw.VendorAMD, VRAMBytes: 16 << 30, LUID: l})
	if err != nil {
		t.Fatal(err)
	}
	v, err := r.Read()
	if err != nil || *v.LoadPct != 63 || *v.VRAMUsedMB != 2048 || *v.VRAMTotalMB != 16384 || *v.ClockMHz != 2400 || *v.TempC != 61.5 {
		t.Errorf("%+v %v", v, err)
	}
	if v.PowerW != nil || v.Missing["powerW"] == "" {
		t.Error("power must be missing with a reason")
	}
	openSensors = func(hw.LUID) (sensorReader, error) { return nil, errors.New("no") }
	r, _ = openWindows(&hw.GPU{Integrated: true, LUID: l})
	v, _ = r.Read()
	if v.TempC != nil || v.Missing["tempC"] == "" || v.VRAMUsedMB != nil || v.Missing["vramUsedMb"] == "" {
		t.Errorf("%+v", v)
	}
}

func TestSMIReaderPieces(t *testing.T) {
	r := &smiReader{index: 0, used: []string{"index", "util", "temp"}}
	for _, p := range []string{"0, 4", "2, 55\r\n1, 9, 9\r\n0, [N/A], 5"} {
		if _, err := r.Write([]byte(p)); err != nil {
			t.Fatal(err)
		}
	}
	v, err := r.Read()
	if err != nil || v.LoadPct == nil || *v.LoadPct != 42 || *v.TempC != 55 {
		t.Fatalf("%+v %v", v, err)
	}
	if v.PowerW != nil || v.Missing["powerW"] == "" {
		t.Error("a column the driver does not have must not read as 0")
	}
	_, _ = r.Write([]byte("6\n"))
	if v, _ = r.Read(); v.LoadPct != nil || v.Missing["loadPct"] == "" || *v.TempC != 56 {
		t.Errorf("N/A must become a reason: %+v", v)
	}
	r.err = errors.New("gone")
	if _, err := r.Read(); err == nil {
		t.Error("a dead nvidia-smi must be an error")
	}
}
