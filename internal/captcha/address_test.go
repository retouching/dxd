package captcha

import (
	"testing"

	"github.com/retouching/dxd.moe/internal/config"
)

// The other tests replace these addresses. They come from the docs of each provider.
func TestAddresses(t *testing.T) {
	t.Parallel()
	for provider, want := range map[string]string{
		config.Turnstile: "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		config.HCaptcha:  "https://api.hcaptcha.com/siteverify",
	} {
		if got := New(Options{Settings: config.Captcha{Provider: provider}}).address; got != want {
			t.Errorf("address of %s = %q; want %q", provider, got, want)
		}
	}
}
