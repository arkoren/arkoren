package gcpcaptcha

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"arkoren.dev/core/options"
)

// Options configures [New]. Hostnames is required; every other field is
// optional. When New receives several literals, each non-zero field of a later
// one replaces the earlier value, the hostname list whole (see [options.Merge]). Formatting and slog methods redact APIKey, so logging an
// Options value never prints the credential. The HTTPClient transport is
// borrowed and shared, never deep-cloned or closed.
//
// Example:
//
//	verifier, err := gcpcaptcha.New(ctx, "shop-prod", "site-key", {
//		Hostnames: {
//			Hostnames: {"shop.example"},
//			APIKey:    "restricted-key",
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = verifier
type Options struct {
	// Hostnames is the allowlist of exact DNS names an assessment may have been
	// issued for. It is required: an omitted or empty list makes New fail with
	// [ErrConfiguration], so a verifier never accepts every hostname by default.
	// Entries must be DNS names without scheme, port or wildcard; they match
	// case-insensitively and exactly, never including subdomains automatically.
	// The list is copied.
	Hostnames []string

	// APIKey selects API-key authentication. Empty selects Application Default
	// Credentials unless HTTPClient supplies authentication. The key is sent as
	// X-Goog-Api-Key, never in the URL, and is redacted when Options is
	// formatted; reading the field returns the secret.
	//
	// Example:
	//
	//	record := gcpcaptcha.Options{
	//		APIKey: "restricted-key",
	//	}
	//	_ = record.String() // Contains [REDACTED], not the key.
	APIKey string

	// HTTPClient borrows a client's transport and snapshots its other fields at
	// New. A non-nil client bypasses ADC: without APIKey it must authenticate
	// requests itself. With APIKey, the key is added and existing transport
	// auth is retained. Redirects are always disabled and timeouts capped at ten
	// seconds. The jar is discarded. The package never closes the client or its
	// transport. Custom transports must respect context, be concurrency-safe and
	// never retry tokens. Nil, the default, selects the default transport and ADC.
	//
	// Example:
	//
	//	record := gcpcaptcha.Options{
	//		HTTPClient: authenticatedClient,
	//	}
	//	_ = record.HTTPClient
	HTTPClient *http.Client
}

// requestTimeout bounds calls even when an injected client has no timeout.
const requestTimeout = 10 * time.Second

// projectPattern prevents path/query injection while allowing project numbers.
var projectPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,127}$`)

// hostnameLabel permits internal hyphens, not empty labels or edge hyphens.
var hostnameLabel = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

// New creates an immutable, concurrently usable verifier. [Options.Hostnames]
// must be nonempty DNS names (no scheme, port or wildcard); the copied allowlist matches
// case-insensitively and exactly, never including subdomains automatically.
// The [Options] layers merge in order before validation, and the project, site
// key and hostnames are validated even when the layers are valid. No assessment
// or readiness I/O occurs during construction.
// Without APIKey or HTTPClient, Google's native ADC discovery uses cloud-platform
// scope and may perform credential-loading I/O. Its synchronous discovery API
// has no context parameter; ctx is checked before and after discovery and passed
// to quota-project lookup. Discovery itself cannot be interrupted through ctx.
// The constructor context is not retained. Token refresh receives each Verify
// request's bounded context; asynchronous background refresh is disabled.
// Credential loading failures wrap ErrConfiguration without SDK diagnostic text.
//
// Example:
//
//	v, err := gcpcaptcha.New(ctx, "shop-prod", "site-key", {
//		Hostnames: {
//			Hostnames: {"shop.example"},
//			APIKey:    apiKey,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_, err = v.Verify(ctx, gcpcaptcha.Input{Token: token, ExpectedAction: "login"})
//	if err != nil {
//		return err
//	}
func New(ctx context.Context, projectID, siteKey string, layers ...Options) (*Verifier, error) {
	settings := options.Merge(layers)
	hostnames := settings.Hostnames

	if err := validateConfig(projectID, siteKey, hostnames); err != nil {
		return nil, err
	}

	client, err := settings.httpClient(ctx)

	if err != nil {
		return nil, err
	}

	return &Verifier{client: client, key: settings.APIKey, siteKey: siteKey,
		endpoint:  "https://recaptchaenterprise.googleapis.com/v1/projects/" + projectID + "/assessments",
		hostnames: hostnames}, nil
}

// validateConfig rejects ambiguous trust boundaries without echoing input.
func validateConfig(projectID, siteKey string, hostnames []string) error {
	if !projectPattern.MatchString(projectID) {
		return fmt.Errorf("gcpcaptcha project ID: %w", ErrConfiguration)
	}

	if strings.TrimSpace(siteKey) == "" || len(hostnames) == 0 {
		return fmt.Errorf("gcpcaptcha site key and hostnames required: %w", ErrConfiguration)
	}

	for _, hostname := range hostnames {
		if !validHostname(hostname) {
			return fmt.Errorf("gcpcaptcha hostname: %w", ErrConfiguration)
		}
	}

	return nil
}

// validHostname restricts allowlist entries to unambiguous ASCII DNS names.
func validHostname(hostname string) bool {
	if len(hostname) == 0 || len(hostname) > 253 {
		return false
	}

	for label := range strings.SplitSeq(hostname, ".") {
		if !hostnameLabel.MatchString(label) {
			return false
		}
	}

	return true
}

// httpClient snapshots client policy without taking ownership of its transport.
func (settings Options) httpClient(ctx context.Context) (*http.Client, error) {
	client := settings.HTTPClient

	if client == nil && settings.APIKey == "" {
		var err error
		client, err = defaultClient(ctx)

		if err != nil {
			return nil, safeError(ErrConfiguration, err)
		}
	}

	if client == nil {
		client = &http.Client{}
	}

	owned := *client
	owned.Jar = nil
	owned.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	if owned.Timeout <= 0 || owned.Timeout > requestTimeout {
		owned.Timeout = requestTimeout
	}

	return &owned, nil
}
