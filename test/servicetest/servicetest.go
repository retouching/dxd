// Package servicetest tells the tests whether the services of test/compose.yaml can run.
package servicetest

import (
	"runtime"
	"testing"
)

// Need skips a test on Windows if it uses a service of test/compose.yaml. These are Linux containers, which the Windows machines of the CI
// cannot run. On the other systems, a missing service must make the test fail.
func Need(t testing.TB) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the services of test/compose.yaml are Linux containers")
	}
}
