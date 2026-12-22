package webpushpush

import (
	"cmp"
	"encoding/base64"
	"errors"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"

	"arkoren.dev/core/options"
	"arkoren.dev/driver/webpush/webpushpush/internal/network"
	"arkoren.dev/foundation/key"
)

// defaultTimeout keeps all network operations finite when Timeout is omitted
// or explicitly reset to zero. Shorter caller deadlines take precedence.
const defaultTimeout = 10 * time.Second

// Options configures [New]. Every field is optional. When [New] receives
// several literals, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]), except AllowedOrigins, whose last non-nil list
// wins even when empty.
//
// Example:
//
//	_, err := webpushpush.New(identity, "mailto:push@example.com", {
//		Timeout: 5 * time.Second,
//	})
//	_ = err
type Options struct {
	// Timeout bounds the complete send. Zero uses ten seconds; negative values
	// fail New. A shorter caller context deadline always wins.
	Timeout time.Duration

	// AllowedOrigins replaces the curated provider policy with exact HTTPS
	// origins, without paths, queries or wildcards. A nil list, the default,
	// keeps the curated policy (Google FCM, Mozilla autopush and Apple push
	// subdomains); a non-nil empty list denies every origin. This is trusted
	// deployment configuration, never subscription input. Addresses resolved at
	// connection time must still be public. New copies the list.
	AllowedOrigins []string
}

// New validates configuration and snapshots key material without network I/O.
// identity must be a validated key.Signing value; contact must be
// a mailto address or an HTTPS URI. Invalid settings return a redacted error.
// The returned driver is safe for concurrent use and requires no shutdown operation.
//
// Example:
//
//	identity, err := key.LoadSigning("vapid-private.pem")
//	if err != nil {
//		return err
//	}
//	driver, err := webpushpush.New(identity, "mailto:push@example.com")
//	if err != nil {
//		return err
//	}
//	_ = driver
func New(identity key.Signing, contact string, layers ...Options) (*Driver, error) {
	settings := options.Merge(layers)

	// An explicitly empty list is stricter than an omitted one, which options.Merge
	// cannot tell apart, so the last list that was set wins here.
	for _, layer := range layers {
		if layer.AllowedOrigins != nil {
			settings.AllowedOrigins = slices.Clone(layer.AllowedOrigins)
		}
	}

	if err := identity.Err(); err != nil {
		return nil, err
	}

	// VAPID requires a fixed-width 32-byte scalar, including leading zeros.
	raw, _ := identity.PrivateKey().Bytes()
	private := base64.RawURLEncoding.EncodeToString(raw)
	public := identity.VAPIDPublicKey()

	contact, err := normalizeContact(contact)

	if err != nil {
		return nil, err
	}

	if settings.Timeout < 0 {
		return nil, errors.New("web push timeout must not be negative")
	}

	if err := network.ValidateOrigins(settings.AllowedOrigins); err != nil {
		return nil, err
	}

	timeout := cmp.Or(settings.Timeout, defaultTimeout)

	return &Driver{
		private: private, public: public, contact: contact,
		origins: slices.Clone(settings.AllowedOrigins), timeout: timeout,
		client: newClient(timeout), authorizations: make(map[string]authorization),
	}, nil
}

// normalizeContact validates a VAPID subject and returns the native library's
// input form: a bare mailbox or an HTTPS URI with a lowercase scheme. The
// library adds mailto: unless it recognizes the exact https: prefix. Validation
// errors never echo personal contact details; mailto accepts one bare mailbox,
// not a display name.
func normalizeContact(contact string) (string, error) {
	if strings.HasPrefix(contact, "mailto:") {
		address := strings.TrimPrefix(contact, "mailto:")
		parsed, err := mail.ParseAddress(address)

		if err != nil || parsed.Address != address {
			return "", errors.New("web push contact must contain one mailto address")
		}

		return address, nil
	}

	parsed, err := url.Parse(contact)

	if err != nil {
		return "", errors.New("web push contact URI is invalid")
	}

	if parsed.Scheme != "https" || parsed.Hostname() == "" {
		return "", errors.New("web push contact must use mailto or https")
	}

	if parsed.User != nil || parsed.Fragment != "" {
		return "", errors.New("web push contact must not contain credentials or a fragment")
	}

	return parsed.String(), nil
}
