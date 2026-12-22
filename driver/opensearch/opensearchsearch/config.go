package opensearchsearch

import (
	"fmt"
	"log/slog"

	"github.com/opensearch-project/opensearch-go/v5/opensearchapi"

	"arkoren.dev/core/service/search"
)

// Options configures [New] and [NewFrom]. Every field is optional and its zero
// value selects the default documented on the field. When a constructor
// receives several literals, each non-zero field of a later one replaces the
// earlier value (see [options.Merge]); a non-empty Nodes list replaces the whole
// earlier list. [NewFrom] uses only IndexPrefix: the client it wraps is already
// configured. Formatting an Options value never reveals a nonempty Password.
//
// Example:
//
//	driver, err := opensearchsearch.New("http://localhost:9200", {
//		IndexPrefix: "shop_",
//		Username:    "search",
//		Password:    os.Getenv("OPENSEARCH_PASSWORD"),
//	})
//	if err != nil {
//		return err
//	}
//	return driver.Start(ctx)
type Options struct {
	// IndexPrefix is put in front of every index name, so several
	// applications or environments can share a cluster: the index "products"
	// of an engine with the prefix "shop_" is the OpenSearch index
	// "shop_products". It is 1 to 64 bytes of [a-z0-9_], or empty (the
	// default) for no prefix; anything else makes the constructor fail.
	// Without a prefix, an index name that starts with an underscore is
	// rejected, because OpenSearch forbids it.
	IndexPrefix string

	// Nodes lists further node addresses, such as "http://os2:9200", beside
	// the address passed to [New]. The client spreads requests over all of
	// them. The default is none. New copies the list. [NewFrom] ignores it.
	Nodes []string

	// Username enables HTTP basic authentication. The default, empty, sends
	// no username. [NewFrom] ignores it.
	Username string

	// Password is the HTTP basic-auth password. The default, empty, sends no
	// password. The native client retains it. It is never printed by
	// [Options.String], [Options.GoString], or [Options.LogValue]. [NewFrom]
	// ignores it.
	Password string

	// Client adjusts the native client configuration after the settings above
	// are applied and before the client is built. Use it for what the driver
	// does not cover: a CA certificate, an API key, request signing, retries,
	// or node discovery. [New] invokes it once; [Driver.Start] never replays
	// it. Keep it free of lifecycle I/O. A nil function, the default, changes
	// nothing; a later layer's hook replaces an earlier one rather than
	// chaining. [NewFrom] ignores it.
	Client func(*opensearchapi.Config)
}

// redacted replaces a non-empty password when [Options] is formatted.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting it cannot call [Options.String] again.
type plainOptions Options

// redact returns a copy of settings whose Password is replaced by a
// placeholder when it is set.
func (settings Options) redact() plainOptions {
	if settings.Password != "" {
		settings.Password = redacted
	}

	return plainOptions(settings)
}

// String formats settings with Password replaced by "[REDACTED]" when set, so
// %v and %+v never print the secret.
//
// Example:
//
//	settings := opensearchsearch.Options{
//		Password: "secret",
//	}
//	fmt.Println(settings.String())
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats settings like [Options.String] for %#v.
//
// Example:
//
//	settings := opensearchsearch.Options{
//		Password: "secret",
//	}
//	fmt.Println(settings.GoString())
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of settings.
//
// Example:
//
//	settings := opensearchsearch.Options{
//		Password: "secret",
//	}
//	fmt.Println(settings.LogValue().String())
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}

// maxPrefixLength is the longest [Options.IndexPrefix], in bytes. With the
// longest index name, 64 bytes, the result stays far below OpenSearch's limit
// of 255 bytes.
const maxPrefixLength = 64

// checkPrefix reports whether prefix is empty or 1 to [maxPrefixLength] bytes
// of [a-z0-9_]. The error wraps [search.ErrInvalidName].
func checkPrefix(prefix string) error {
	if len(prefix) > maxPrefixLength {
		return fmt.Errorf("opensearch: index prefix: %w: want at most %d bytes", search.ErrInvalidName, maxPrefixLength)
	}

	for _, char := range []byte(prefix) {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9', char == '_':
		default:
			return fmt.Errorf("opensearch: index prefix %q: %w: want only a-z, 0-9, and _", prefix, search.ErrInvalidName)
		}
	}

	return nil
}
