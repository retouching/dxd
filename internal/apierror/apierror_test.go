package apierror_test

import (
	"net/http"
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/retouching/dxd.moe/internal/apierror"
)

func TestCodesMatchTheDocs(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile("../../docs/api.md")
	if err != nil {
		t.Fatal(err)
	}
	documented := map[string]int{}
	for _, row := range regexp.MustCompile("(?m)^\\| `([a-z_]+)` \\| (\\d{3}) \\|").FindAllStringSubmatch(string(page), -1) {
		documented[row[1]], _ = strconv.Atoi(row[2])
	}
	for _, code := range apierror.Codes() {
		if got, want := code.Status(), documented[string(code)]; got != want {
			t.Errorf("%s: Status() = %d; docs/api.md has %d", code, got, want)
		}
		delete(documented, string(code))
	}
	if len(documented) > 0 {
		t.Errorf("codes only in docs/api.md: %v", documented)
	}
}

func TestRateLimitedRoundsUp(t *testing.T) {
	t.Parallel()
	for after, want := range map[time.Duration]string{0: "1", 1500 * time.Millisecond: "2", time.Minute: "60"} {
		if got := apierror.RateLimited(after).Header.Get("Retry-After"); got != want {
			t.Errorf("RateLimited(%v) Retry-After = %q; want %q", after, got, want)
		}
	}
	if got := apierror.Internal().Code.Status(); got != http.StatusInternalServerError {
		t.Errorf("Internal() status = %d", got)
	}
}
