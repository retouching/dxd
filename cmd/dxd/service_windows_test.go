package main

import (
	"log/slog"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows/svc"
)

func TestEventsHaveTheLevelOfTheirRecord(t *testing.T) {
	t.Parallel()
	var got []string
	writer := func(level string) eventWriter {
		return func(_ uint32, text string) error { got = append(got, level+" "+text); return nil }
	}
	log := slog.New(newEventHandler(writer("info"), writer("warning"), writer("error"), slog.LevelInfo)).With(slog.String("request", "a"))
	log.DebugContext(t.Context(), "hidden")
	log.InfoContext(t.Context(), "started")
	log.WithGroup("disk").WarnContext(t.Context(), "nearly full", slog.String("time", "now"))
	log.ErrorContext(t.Context(), "stopped")
	want := []string{"info msg=started request=a", `warning msg="nearly full" request=a disk.time=now`, "error msg=stopped request=a"}
	if !slices.Equal(got, want) {
		t.Errorf("events = %q; want %q", got, want)
	}
}

func TestLongEventIsCut(t *testing.T) {
	t.Parallel()
	var got string
	line := strings.Repeat("é", maxEvent) + "\n"
	count, err := eventWriter(func(_ uint32, text string) error { got = text; return nil }).Write([]byte(line))
	if err != nil || count != len(line) {
		t.Errorf("Write() = %d, %v; want %d", count, err, len(line))
	}
	if want := strings.Repeat("é", maxEvent/2); got != want {
		t.Errorf("event of %d bytes; want %d", len(got), len(want))
	}
}

// TestServiceEndsWithTheExitCode uses commands that end by themselves. test/e2e runs the server as a service.
func TestServiceEndsWithTheExitCode(t *testing.T) {
	t.Parallel()
	for argument, want := range map[string]uint32{"generate": 0, "other": exitError} {
		var output strings.Builder
		s := &service{app: &app{input: strings.NewReader(""), output: &output, errors: &output}, arguments: []string{"dxd", "keys", argument}}
		status := make(chan svc.Status, 1)
		specific, code := s.Execute(nil, nil, status)
		if code != want || specific != (want != 0) {
			t.Errorf("dxd keys %s: Execute() = %v, %d; want the code %d", argument, specific, code, want)
		}
		if first := <-status; first.State != svc.StartPending {
			t.Errorf("first state = %d; want %d", first.State, svc.StartPending)
		}
	}
}
