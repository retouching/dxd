package cleanup

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/retouching/dxd.moe/internal/database"
)

type fake struct {
	mu     sync.Mutex
	steps  []string
	locked atomic.Bool
}

func (f *fake) add(step string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps = append(f.steps, step)
	return errors.New("one failed step does not stop the others")
}

func (f *fake) LockCleanup(context.Context) (func(), error) {
	if f.locked.Load() {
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

// run starts the service. The returned function ends it.
func run(t *testing.T, state *fake) (service *Service, stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	service = New(state, state, state, state, slog.New(slog.DiscardHandler), time.Now)
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.Run(ctx)
	}()
	return service, func() { cancel(); <-done }
}

const once = "lock expired uploads accounts expired outdated erase release "

// want checks the number of runs since the start.
func (f *fake) want(t *testing.T, count int) {
	t.Helper()
	synctest.Wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	steps := ""
	for _, step := range f.steps {
		steps += step + " "
	}
	if steps != strings.Repeat(once, count) {
		t.Errorf("steps = %q; want %d times %q", steps, count, once)
	}
}

func TestRun(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		state := &fake{}
		_, stop := run(t, state)
		defer stop()
		for count := 1; count <= 3; count++ {
			state.want(t, count)
			time.Sleep(interval)
		}
	})
}

func TestWake(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		state := &fake{}
		service, stop := run(t, state)
		defer stop()
		state.want(t, 1)
		service.Wake()
		state.want(t, 2)
		time.Sleep(interval - time.Second)
		state.want(t, 2)
	})
}

func TestLockedByAnotherProcess(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		state := &fake{}
		state.locked.Store(true)
		service, stop := run(t, state)
		defer stop()
		state.want(t, 0)
		service.Wake()
		state.want(t, 0)
		state.locked.Store(false)
		time.Sleep(retry)
		state.want(t, 1)
	})
}
