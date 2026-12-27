package album_test

import (
	"strings"
	"testing"

	"github.com/retouching/dxd.moe/internal/album"
)

func TestValidName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"Summer 2026": true, "été ✨ / plage": true, strings.Repeat("é", 100): true, strings.Repeat("a", 101): false,
		"": false, "  ": false, "a\nb": false, "a\x00": false, "\xff": false, "a\u202eb": false,
	} {
		if got := album.ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v; want %v", name, got, want)
		}
	}
}
