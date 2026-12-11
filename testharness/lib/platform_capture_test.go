package lib

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
)

func TestPlatformCaptureReadsChecks(t *testing.T) {
	var log bytes.Buffer
	out, err := PlatformCapture(&log)
	if err != nil {
		t.Fatal(err)
	}
	var c Checks
	c.Check("holds", true)
	c.Check("breaks", false, "detail: with a colon")
	c.Known("deviates", false, "spec says otherwise")
	c.Known("was fixed", true, "spec says otherwise")
	fmt.Print("partial line without a newline")
	out.Stop()

	if out.Passed != 1 {
		t.Errorf("passed %d, want 1", out.Passed)
	}
	if want := []string{"breaks"}; !reflect.DeepEqual(out.Failed, want) {
		t.Errorf("failed %q, want %q", out.Failed, want)
	}
	if want := []string{"deviates"}; !reflect.DeepEqual(out.Known, want) || !reflect.DeepEqual(c.KnownDeviations(), want) {
		t.Errorf("known %q (checks %q), want %q", out.Known, c.KnownDeviations(), want)
	}
	if want := []string{"was fixed"}; !reflect.DeepEqual(out.Fixed, want) {
		t.Errorf("fixed %q, want %q", out.Fixed, want)
	}
	if !bytes.Contains(log.Bytes(), []byte("partial line without a newline")) {
		t.Errorf("log misses the last partial line: %q", log.String())
	}
}
