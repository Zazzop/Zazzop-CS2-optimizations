package live

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

type fakeReader struct {
	mu     sync.Mutex
	vals   []gpu.Reading
	closed bool
}

func (f *fakeReader) Read() (gpu.Reading, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.vals) == 0 {
		return gpu.Reading{}, errors.New("GPU lost")
	}
	v := f.vals[0]
	f.vals = f.vals[1:]
	return v, nil
}
func (f *fakeReader) Source() string { return "fake" }
func (f *fakeReader) Close()         { f.closed = true }

func TestGPUSource(t *testing.T) {
	defer func(a func(*cli.Ctx) (*hw.GPU, error), b func(*cli.Ctx, *hw.GPU) (gpu.Reader, error), e, r time.Duration) {
		renderGPU, openReader, every, gpuRetry = a, b, e, r
	}(renderGPU, openReader, every, gpuRetry)
	every, gpuRetry = time.Millisecond, time.Hour
	renderGPU = func(*cli.Ctx) (*hw.GPU, error) { return &hw.GPU{Name: "Test GPU"}, nil }
	f := &fakeReader{vals: []gpu.Reading{
		{LoadPct: F(50), Missing: map[string]string{"powerW": "not reported"}},
		{LoadPct: F(60), PowerW: F(100), Missing: map[string]string{"tempC": "x"}},
	}}
	openReader = func(*cli.Ctx, *hw.GPU) (gpu.Reader, error) { return f, nil }

	s := Snapshot{Notes: map[string]string{}}
	var seen []Snapshot
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	runGPU(ctx, tc.Ctx, func(fn func(*Snapshot)) {
		fn(&s)
		c := s
		c.Notes = map[string]string{}
		for k, v := range s.Notes {
			c.Notes[k] = v
		}
		if seen = append(seen, c); len(seen) == 3 {
			cancel()
		}
	})
	if len(seen) != 3 {
		t.Fatalf("%d updates", len(seen))
	}
	if a := seen[0]; a.GPU.Name != "Test GPU" || *a.GPU.LoadPct != 50 || a.GPU.PowerW != nil || a.Notes["gpu.powerW"] != "not reported" {
		t.Errorf("first: %+v", a)
	}
	if b := seen[1]; *b.GPU.PowerW != 100 || b.Notes["gpu.powerW"] != "" || b.Notes["gpu.tempC"] != "x" {
		t.Errorf("a reason must go away with the value: %+v", b)
	}
	if e := seen[2]; e.GPU.LoadPct != nil || e.Notes["gpu.loadPct"] != "GPU lost" {
		t.Errorf("a lost GPU must not keep old values: %+v", e)
	}
	if !f.closed {
		t.Error("reader left open")
	}
}

func TestCPUMHz(t *testing.T) {
	if v, ok := cpuMHz(map[string]float64{ctrPerf: 150, ctrFreq: 2600}); !ok || v != 3900 {
		t.Errorf("%v %v", v, ok)
	}
	if _, ok := cpuMHz(map[string]float64{ctrFreq: 2600}); ok {
		t.Error("half a reading is no reading")
	}
}
