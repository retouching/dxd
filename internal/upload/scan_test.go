package upload

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestScanGoesOnBetweenRequests(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var s scans
		started := 0
		run := func(ctx context.Context) (string, error) {
			started++
			select {
			case <-time.After(50 * time.Second):
				return "Win.Test", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		request, leave := context.WithCancel(t.Context())
		for range 2 {
			if _, err := s.start(request, "a", run).wait(request, scanWait); !errors.Is(err, ErrScanning) {
				t.Errorf("wait() error = %v; want ErrScanning", err)
			}
		}
		leave() // the end of a request does not stop its scan
		if threat, err := s.start(request, "a", run).wait(t.Context(), scanWait); threat != "Win.Test" || err != nil {
			t.Errorf("wait() = %q, %v; want the threat", threat, err)
		}
		// The verdict stays for a request that did not get it.
		if threat, err := s.start(t.Context(), "a", run).wait(t.Context(), scanWait); threat != "Win.Test" || err != nil || started != 1 {
			t.Errorf("wait() = %q, %v after %d scans; want the same threat after 1", threat, err, started)
		}
		time.Sleep(verdictLifetime)
		synctest.Wait()
		if len(s.known) != 0 {
			t.Errorf("%d verdicts kept after %v; want none", len(s.known), verdictLifetime)
		}
	})
}

func TestFailedScanStartsAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var s scans
		broken := errors.New("broken")
		if _, err := s.start(t.Context(), "a", func(context.Context) (string, error) { return "", broken }).wait(t.Context(), 0); !errors.Is(err, broken) {
			t.Errorf("wait() error = %v; want %v", err, broken)
		}
		synctest.Wait()
		if _, err := s.start(t.Context(), "a", func(context.Context) (string, error) { return "", nil }).wait(t.Context(), 0); err != nil {
			t.Errorf("wait() error = %v for the second scan; want nil", err)
		}
		s.drop("a")
	})
}

func TestStoppedScans(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		endless := func(ctx context.Context) (string, error) { <-ctx.Done(); return "", ctx.Err() }
		var s scans
		cancelled, running := s.start(t.Context(), "a", endless), s.start(t.Context(), "b", endless)
		s.drop("a")
		s.drop("unknown")
		if _, err := cancelled.wait(t.Context(), 0); !errors.Is(err, context.Canceled) {
			t.Errorf("wait() error = %v after a cancellation; want Canceled", err)
		}
		if _, err := running.wait(t.Context(), time.Second); !errors.Is(err, ErrScanning) {
			t.Errorf("wait() error = %v for another upload; want ErrScanning", err)
		}
		s.close()
		for name, current := range map[string]*scan{"running": running, "late": s.start(t.Context(), "c", endless)} {
			if _, err := current.wait(t.Context(), time.Second); !errors.Is(err, context.Canceled) {
				t.Errorf("wait() of the %s scan error = %v once closed; want Canceled", name, err)
			}
		}
	})
}

func TestClientLeavesDuringAScan(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var s scans
		request, leave := context.WithCancel(t.Context())
		current := s.start(request, "a", func(ctx context.Context) (string, error) { <-ctx.Done(); return "", ctx.Err() })
		leave()
		if _, err := current.wait(request, 0); !errors.Is(err, context.Canceled) {
			t.Errorf("wait() error = %v; want Canceled", err)
		}
		s.close()
	})
}
