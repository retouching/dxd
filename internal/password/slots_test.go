package password

import (
	"testing"
	"testing/synctest"
)

func TestFilePasswordsLeaveASlotForLogins(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		hasher := NewHasher(Params{Passes: 1, Memory: 64, Threads: 1})
		hash, err := hasher.Hash(t.Context(), "account password")
		if err != nil {
			t.Fatal(err)
		}
		// Every slot that file passwords can use is taken.
		busy := cap(hasher.files)
		for range busy {
			hasher.files <- struct{}{}
			hasher.slots <- struct{}{}
		}
		done := false
		go func() {
			_, _ = hasher.Key(t.Context(), "file password", NewSalt())
			done = true
		}()
		synctest.Wait()
		if done {
			t.Error("Key() ended while the slots of file passwords are taken; want it to wait")
		}
		if match, _, err := hasher.Verify(t.Context(), hash, "account password"); !match || err != nil {
			t.Errorf("Verify() = %v, %v while file passwords wait; want true, nil", match, err)
		}
		for range busy {
			<-hasher.slots
			<-hasher.files
		}
		synctest.Wait()
		if !done {
			t.Error("Key() still waits with free slots")
		}
	})
}
