package keylock

import (
	"sync"
	"testing"
)

func TestLock(t *testing.T) {
	t.Parallel()
	locks := &Locks{}
	counters := map[string]*int{"a": new(int), "b": new(int)}
	var group sync.WaitGroup
	for range 100 {
		for key, counter := range counters {
			group.Go(func() {
				defer locks.Lock(key)()
				*counter++
			})
		}
	}
	group.Wait()
	for key, counter := range counters {
		if *counter != 100 {
			t.Errorf("counter %s = %d; want 100", key, *counter)
		}
	}
	if len(locks.locks) != 0 {
		t.Errorf("%d locks left; want 0", len(locks.locks))
	}
	defer locks.Lock("a")()
	locks.Lock("b")() // another key does not wait
}
