package lib

import (
	"bufio"
	"io"
	"os"
	"strings"
	"sync"
)

// PlatformOutput copies what a journey prints and reads the expectations Checks reports in it.
type PlatformOutput struct {
	Passed int      // expectations that held
	Failed []string // expectations that failed
	Known  []string // known deviations that reproduced (Checks.Known)
	Fixed  []string // known deviations that no longer reproduce

	mu   sync.Mutex
	orig *os.File
	w    *os.File
	done chan struct{}
}

// PlatformCapture redirects os.Stdout until Stop, copying each line to the former stdout and to log.
func PlatformCapture(log io.Writer) (*PlatformOutput, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	o := &PlatformOutput{orig: os.Stdout, w: w, done: make(chan struct{})}
	out := io.Writer(o.orig)
	if log != nil {
		out = io.MultiWriter(o.orig, log)
	}
	os.Stdout = w
	go func() {
		defer close(o.done)
		defer r.Close()
		br := bufio.NewReader(r)
		for {
			line, err := br.ReadString('\n')
			if line != "" {
				_, _ = io.WriteString(out, line)
				o.read(strings.TrimRight(line, "\r\n"))
			}
			if err != nil {
				return
			}
		}
	}()
	return o, nil
}

// Stop restores os.Stdout and waits for the copy to finish.
func (o *PlatformOutput) Stop() {
	if os.Stdout == o.w {
		os.Stdout = o.orig
	}
	o.w.Close()
	<-o.done
}

// read records the expectation a line of Checks reports.
func (o *PlatformOutput) read(line string) {
	line = strings.TrimSpace(line)
	o.mu.Lock()
	defer o.mu.Unlock()
	switch {
	case strings.HasPrefix(line, "✅"):
		if i := strings.Index(line, " (known deviation "); i > 0 && strings.HasSuffix(line, "no longer reproduces)") {
			o.Fixed = append(o.Fixed, strings.TrimSpace(strings.TrimPrefix(line[:i], "✅")))
			return
		}
		o.Passed++
	case strings.HasPrefix(line, "⚠"):
		if i := strings.Index(line, ": known deviation"); i > 0 {
			o.Known = append(o.Known, strings.TrimSpace(strings.TrimLeft(line[:i], "⚠️ ")))
		}
	case strings.HasPrefix(line, "❌"):
		name := strings.TrimSpace(strings.TrimPrefix(line, "❌"))
		if i := strings.Index(name, ": "); i > 0 {
			name = name[:i]
		}
		o.Failed = append(o.Failed, name)
	}
}
