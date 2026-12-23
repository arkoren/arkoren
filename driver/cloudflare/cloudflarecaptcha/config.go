package cloudflarecaptcha

import (
	"cmp"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"arkoren.dev/core/options"
)

// Options configures [New]. Hostnames is required; every other field is
// optional. When New receives several literals, each non-zero field of a later
// one replaces the earlier value, the hostname list whole (see [options.Merge]). Native transports remain shared and must be
// concurrency-safe. The server secret is a required argument of New, not a
// field, so formatting an Options value never prints a credential.
//
// Example:
//
//	verifier, err := cloudflarecaptcha.New("secret", {
//		Hostnames: {
//			Hostnames: {"example.com"},
//			Timeout:   3 * time.Second,
//		},
//	})
//	_, _ = verifier, err
type Options struct {
	// Hostnames is the allowlist of exact hostnames a token may have been
	// issued for. It is required: an omitted or empty list makes New fail with
	// [ErrConfiguration], so a verifier never accepts every hostname by default.
	// Entries must be nonempty bare hostnames, without schemes, ports,
	// wildcards, paths or whitespace. Matching is case-sensitive and has no
	// implicit subdomain support. The list is copied.
	Hostnames []string

	// HTTPClient is borrowed without changing it. New snapshots its fields,
	// replaces CheckRedirect to reject redirects, and retains its transport and
	// jar; configure those before construction. Neither client nor transport is
	// closed. A shorter native timeout still wins. Nil, the default, selects a
	// fresh standard client.
	//
	// Example:
	//
	//	record := cloudflarecaptcha.Options{
	//		HTTPClient: &http.Client{
	//			Timeout: time.Second,
	//		},
	//	}
	//	_ = record.HTTPClient
	HTTPClient *http.Client

	// Timeout is the total operation limit, including response reading.
	// Zero, the default, selects ten seconds; negative values fail construction
	// with ErrConfiguration, so no value removes the limit. Earlier context
	// deadlines win.
	//
	// Example:
	//
	//	record := cloudflarecaptcha.Options{
	//		Timeout: 2 * time.Second,
	//	}
	//	_ = record.Timeout
	Timeout time.Duration
}

// New validates completed settings without network I/O. Secret must be nonblank;
// [Options.Hostnames] must contain at least one nonempty exact hostname, without
// schemes, ports, wildcards, paths or whitespace. Matching is case-sensitive and
// has no implicit subdomain support. The allowlist is copied when the [Options]
// layers merge. The returned verifier owns its settings independently of the
// caller's literals and has no lifecycle or readiness methods.
//
// Example:
//
//	v, err := cloudflarecaptcha.New("server-secret", {
//		Hostnames: {
//			Hostnames: {"example.com"},
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_, err = v.Verify(ctx, cloudflarecaptcha.Input{Token: token})
//	return err
func New(secret string, layers ...Options) (*Verifier, error) {
	settings := options.Merge(layers)
	hostnames := settings.Hostnames

	if strings.TrimSpace(secret) == "" || len(hostnames) == 0 {
		return nil, fmt.Errorf("turnstile secret and hostnames required: %w", ErrConfiguration)
	}

	if err := validateHostnames(hostnames); err != nil {
		return nil, err
	}

	if settings.Timeout < 0 {
		return nil, fmt.Errorf("turnstile timeout must not be negative: %w", ErrConfiguration)
	}

	settings.Timeout = cmp.Or(settings.Timeout, 10*time.Second)
	client := http.Client{}

	if settings.HTTPClient != nil {
		client = *settings.HTTPClient
	}

	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	return &Verifier{secret: secret, hostnames: hostnames, client: client, timeout: settings.Timeout}, nil
}

// validateHostnames rejects unsafe allowlist syntax without including configured
// values in diagnostics. Exact comparison remains the authorization boundary.
func validateHostnames(hostnames []string) error {
	for _, hostname := range hostnames {
		if hostname == "" || strings.ContainsAny(hostname, ":/*\\?#@") || strings.ContainsFunc(hostname, unicode.IsSpace) {
			return fmt.Errorf("turnstile hostnames must be nonempty bare hostnames: %w", ErrConfiguration)
		}
	}

	return nil
}
