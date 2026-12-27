package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"golang.org/x/term"
)

const (
	// maxWaiting is the size of the log that waits for the terminal, about 5,000 requests.
	maxWaiting = 1 << 20
	// lastLines is the time left to write the end of the log when the program stops.
	lastLines = 2 * time.Second
)

// terminalLog writes the log of the server in a terminal. A terminal makes the programs wait while someone selects text in it,
// so only the goroutine of the log waits, and not the requests.
type terminalLog struct {
	output io.Writer
	wake   chan struct{}
	done   chan struct{}

	mu      sync.Mutex
	waiting []byte
	lost    int
	closed  bool
}

func newTerminalLog(ctx context.Context, output io.Writer) *terminalLog {
	l := &terminalLog{output: output, wake: make(chan struct{}, 1), done: make(chan struct{})}
	go l.run(ctx)
	return l
}

// Write adds a line without waiting for the terminal. Once too many lines wait, it only counts the next ones.
func (l *terminalLog) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.closed:
		return 0, os.ErrClosed
	case len(l.waiting)+len(line) > maxWaiting:
		l.lost++
	default:
		l.waiting = append(l.waiting, line...)
	}
	select {
	case l.wake <- struct{}{}:
	default: // the goroutine has not read the previous signal
	}
	return len(line), nil
}

func (l *terminalLog) run(ctx context.Context) {
	defer close(l.done)
	for range l.wake {
		l.mu.Lock()
		lines, lost := l.waiting, l.lost
		l.waiting, l.lost = nil, 0
		l.mu.Unlock()
		_, _ = l.output.Write(lines)
		if lost > 0 {
			slog.New(slog.NewTextHandler(l.output, nil)).WarnContext(ctx, "log lines lost, the terminal was stopped", slog.Int("count", lost))
		}
	}
}

// Close writes the last lines, unless the terminal is still stopped.
func (l *terminalLog) Close() error {
	l.mu.Lock()
	if !l.closed {
		l.closed = true
		close(l.wake)
	}
	l.mu.Unlock()
	select {
	case <-l.done:
	case <-time.After(lastLines):
	}
	return nil
}

// serverLog returns where the server writes its log, and how to end it. Files and pipes get each line at once.
func (a *app) serverLog(ctx context.Context) (output io.Writer, end func() error) {
	file, ok := a.errors.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return a.errors, func() error { return nil }
	}
	log := newTerminalLog(ctx, file)
	return log, log.Close
}
