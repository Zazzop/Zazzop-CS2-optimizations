package bench

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

// All captures here are SYNTHETIC.

func TestParseCapFrameXCSV(t *testing.T) {
	in := "//GameName=Counter-Strike 2\n//ProcessName=cs2.exe\n//Comment=a,b;c\r\n" +
		"TimeInSeconds,MsBetweenPresents,Dropped,FrameType\n" +
		"0.1,2.0,0,Application\n0.2,3.0,1,Application\n0.3,1.0,0,Intel XeSS-FG\n0.4,4.0,0,NotSet\n0.5,2"
	c, err := ParseCSV(strings.NewReader(in), "cs2.exe")
	if err != nil {
		t.Fatal(err)
	}
	if c.Application != "cs2.exe" || len(c.Frames) != 3 || *c.Dropped != 1 || c.Generated != 1 {
		t.Errorf("%+v, %d frames", c, len(c.Frames))
	}
	if _, err := ParseCSV(strings.NewReader(in), "other.exe"); err == nil || !strings.Contains(err.Error(), "capture of cs2.exe") {
		t.Errorf("another program: %v", err)
	}
}

func TestParseSpreadsheetCSV(t *testing.T) {
	for _, sep := range []string{";", "\t"} {
		in := strings.Join([]string{"Application", "FrameTime", "DisplayedTime"}, sep) + "\r\n" +
			strings.Join([]string{"cs2.exe", "2,5", "2,5"}, sep) + "\r\n" + strings.Join([]string{"cs2.exe", "3,5", "NA"}, sep) + "\r\n"
		c, err := ParseCSV(strings.NewReader(in), "")
		if err != nil || len(c.Frames) != 2 || c.Frames[0].FrameTimeMs != 2.5 || *c.Dropped != 1 {
			t.Errorf("separator %q: %+v %v", sep, c, err)
		}
	}
}

func TestParseBusyPlusWait(t *testing.T) {
	c, err := ParseCSV(strings.NewReader("Application,CPUBusy,CPUWait\ncs2.exe,2,0.5\ncs2.exe,2,NA\n"), "")
	if err != nil || len(c.Frames) != 1 || c.Frames[0].FrameTimeMs != 2.5 || c.Columns["ft"] != "CPUBusy + CPUWait" || c.Dropped != nil {
		t.Errorf("%+v %v", c, err)
	}
	if _, err := ParseCSV(strings.NewReader("Application,CPUBusy\ncs2.exe,2\n"), ""); err == nil {
		t.Error("the busy time alone is no frame time")
	}
}

func TestWriteFramesRoundTrip(t *testing.T) {
	n := math.NaN()
	want := []Frame{{2.5, 2, 1, 2.4, n, 7, "Hardware: Independent Flip"}, {3, n, n, n, n, n, ""}}
	var b bytes.Buffer
	if err := writeFrames(&b, "cs2.exe", want); err != nil {
		t.Fatal(err)
	}
	c, err := ParseCSV(&b, "cs2.exe")
	if err != nil || len(c.Frames) != 2 {
		t.Fatalf("%+v %v", c, err)
	}
	if f := c.Frames[0]; f.FrameTimeMs != 2.5 || f.GPUBusyMs != 1 || f.InputMs != 7 || !math.IsNaN(f.ClickToPhoton) || f.PresentMode != want[0].PresentMode {
		t.Errorf("%+v", f)
	}
}
