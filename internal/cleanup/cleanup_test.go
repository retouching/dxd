package cleanup

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
)

type fake struct {
	mu     sync.Mutex
	steps  []string
	locked bool
}

func (f *fake) add(step string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps = append(f.steps, step)
	return errors.New("one failed step does not stop the others")
}

func (f *fake) LockCleanup(context.Context) (func(), error) {
	if f.locked {
		return nil, database.ErrLocked
	}
	_ = f.add("lock")
	return func() { _ = f.add("release") }, nil
}

func (f *fake) DeleteExpired(context.Context, int64) error { return f.add("expired") }
func (f *fake) EraseDeleted(context.Context) error         { return f.add("erase") }
func (f *fake) UpdateOutdated(context.Context) error       { return f.add("outdated") }
func (f *fake) CancelExpired(context.Context, int64) error { return f.add("uploads") }
func (f *fake) FinishDeletions(context.Context) error      { return f.add("accounts") }

func TestRun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		state := &fake{}
		service := New(state, state, state, state, slog.New(slog.DiscardHandler), time.Now)
		done := make(chan struct{})
		go func() {
			defer close(done)
			service.Run(ctx)
		}()
		once := "lock expired uploads accounts expired outdated erase release"
		for count := 1; count <= 3; count++ {
			synctest.Wait()
			state.mu.Lock()
			if want := strings.Repeat(once+" ", count); strings.Join(state.steps, " ")+" " != want {
				t.Errorf("steps = %q; want %q", state.steps, want)
			}
			state.mu.Unlock()
			time.Sleep(interval)
		}
		cancel()
		<-done
	})
}

func TestLockedByAnotherProcess(t *testing.T) {
	t.Parallel()
	state := &fake{locked: true}
	New(state, state, state, state, slog.New(slog.DiscardHandler), time.Now).once(t.Context())
	if !slices.Equal(state.steps, nil) {
		t.Errorf("steps = %q; want none", state.steps)
	}
}
