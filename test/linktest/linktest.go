// Package linktest makes symbolic links for the tests.
package linktest

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"testing"
)

const privilegeNotHeld = syscall.Errno(1314) // ERROR_PRIVILEGE_NOT_HELD, which the syscall package only has on Windows

// Symlink makes a link to a target. Windows only lets administrators do it, or everyone in developer mode: it skips the test for the
// others. Any other failure makes the test fail.
func Symlink(t testing.TB, target, link string) {
	t.Helper()
	err := os.Symlink(target, link)
	if runtime.GOOS == "windows" && errors.Is(err, privilegeNotHeld) {
		t.Skipf("only an administrator can create a link: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
}
