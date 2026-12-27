package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// terminal makes its writers wait while it is stopped.
type terminal struct {
	text    bytes.Buffer
	started chan struct{} // closed when the terminal starts again
}

func (s *terminal) Write(data []byte) (int, error) {
	<-s.started
	return s.text.Write(data)
}

func TestTerminalLog(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		screen := &terminal{started: make(chan struct{})}
		log := newTerminalLog(t.Context(), screen)
		write := func(line string) {
			t.Helper()
			before := time.Now()
			if n, err := log.Write([]byte(line)); err != nil || n != len(line) || time.Since(before) != 0 {
				t.Errorf("Write() = %d, %v after %v; want %d at once", n, err, time.Since(before), len(line))
			}
		}
		write("first\n")
		synctest.Wait() // the goroutine waits for the terminal
		write("second\n")
		write(strings.Repeat("a", maxWaiting-len("second\n")-1) + "\n")
		write("lost\n")
		write("lost too\n")
		close(screen.started)
		synctest.Wait()
		write("last\n")
		if err := log.Close(); err != nil {
			t.Error(err)
		}
		lines := strings.Split(screen.text.String(), "\n")
		if len(lines) != 6 || lines[0] != "first" || lines[1] != "second" || !strings.Contains(lines[3], "count=2") || lines[4] != "last" {
			for i := range lines {
				lines[i] = lines[i][:min(len(lines[i]), 100)]
			}
			t.Errorf("log = %q; want every line in order, then 2 lost ones before the last", lines)
		}
		if _, err := log.Write([]byte("late\n")); !errors.Is(err, os.ErrClosed) {
			t.Errorf("Write() after Close() error = %v; want ErrClosed", err)
		}
	})
}

// TestTerminalLogStopped ends the program while the terminal is still stopped.
func TestTerminalLogStopped(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		screen := &terminal{started: make(chan struct{})}
		log := newTerminalLog(t.Context(), screen)
		if _, err := log.Write([]byte("line\n")); err != nil {
			t.Error(err)
		}
		before := time.Now()
		_ = log.Close()
		if waited := time.Since(before); waited != lastLines {
			t.Errorf("Close() waited %v; want %v", waited, lastLines)
		}
		close(screen.started) // ends the goroutine
	})
}
