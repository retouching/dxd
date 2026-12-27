package account_test

import (
	"strings"
	"testing"

	"github.com/retouching/dxd.moe/internal/account"
)

func TestValidUsername(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"abc": true, "Issei_01-x": true, strings.Repeat("a", 32): true, "ab": false, strings.Repeat("a", 33): false, "": false, "a b": false, "a.b": false,
		"élise": false, "abc\n": false,
	} {
		if got := account.ValidUsername(name); got != want {
			t.Errorf("ValidUsername(%q) = %v; want %v", name, got, want)
		}
	}
}
