package password

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func TestFileAndAlbumPasswordsLeaveASlotForLogins(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		hasher := NewHasher(Params{Passes: 1, Memory: 64, Threads: 1})
		hash, err := hasher.Hash(t.Context(), "account password")
		if err != nil {
			t.Fatal(err)
		}
		// Every slot that file and album passwords can use is taken.
		busy := cap(hasher.files)
		for range busy {
			hasher.files <- struct{}{}
			hasher.slots <- struct{}{}
		}
		var done atomic.Int64
		for name, run := range map[string]func() error{
			"Key":         func() error { _, err := hasher.Key(t.Context(), "file password", NewSalt()); return err },
			"HashAlbum":   func() error { _, err := hasher.HashAlbum(t.Context(), "album password"); return err },
			"VerifyAlbum": func() error { _, err := hasher.VerifyAlbum(t.Context(), hash, "album password"); return err },
		} {
			go func() {
				if err := run(); err != nil {
					t.Errorf("%s() error = %v; want nil", name, err)
				}
				done.Add(1)
			}()
		}
		synctest.Wait()
		if done.Load() != 0 {
			t.Errorf("%d calls ended while the slots of file and album passwords are taken; want them to wait", done.Load())
		}
		if match, _, err := hasher.Verify(t.Context(), hash, "account password"); !match || err != nil {
			t.Errorf("Verify() = %v, %v while file and album passwords wait; want true, nil", match, err)
		}
		for range busy {
			<-hasher.slots
			<-hasher.files
		}
		synctest.Wait()
		if done.Load() != 3 {
			t.Errorf("%d calls ended with free slots; want 3", done.Load())
		}
	})
}
