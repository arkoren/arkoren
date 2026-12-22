package natsbroadcast

import (
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
)

// redacted replaces nonempty secrets in Options's diagnostic copy. It also
// replaces complete URL entries when their authority cannot be identified.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting the redacted copy cannot reenter Options's fmt methods.
type plainOptions Options

// redact produces the method-free diagnostic copy used by Options's renderers.
// It detaches URLs before replacing userinfo or ambiguous entries, and replaces
// nonempty Password, Token, and NKeySeed fields. Empty secrets remain empty;
// native objects and other fields are retained, not recursively sanitized.
func (settings Options) redact() plainOptions {
	settings.URLs = slices.Clone(settings.URLs)

	for index, value := range settings.URLs {
		settings.URLs[index] = redactURL(value)
	}

	if settings.Password != "" {
		settings.Password = redacted
	}

	if settings.Token != "" {
		settings.Token = redacted
	}

	if settings.NKeySeed != "" {
		settings.NKeySeed = redacted
	}

	return plainOptions(settings)
}

// redactURL hides userinfo, including passwordless NATS tokens. Entries that
// cannot be parsed with a nonempty authority hostname are replaced wholesale:
// schemeless credentials can otherwise survive in opaque or path text. This
// diagnostic policy does not normalize native connection inputs. Comma-separated
// server entries are handled independently; parse errors are never printed.
func redactURL(value string) string {
	values := strings.Split(value, ",")

	for index, value := range values {
		parsed, err := url.Parse(value)

		if err != nil || parsed.Hostname() == "" {
			values[index] = redacted
			continue
		}

		if parsed.User != nil {
			parsed.User = url.User(redacted)
		}

		values[index] = parsed.String()
	}

	return strings.Join(values, ",")
}

// Format implements [fmt.Formatter] so numeric, boolean, and unknown verbs
// cannot bypass redaction through fmt's ordinary field-by-field fallback. Value
// verbs retain String/GoString output; other verbs format the redacted string,
// preserving width, precision, and string quoting/encoding. It never changes
// the record. Go bypasses this method for %T, %p, and invalid %w; see [Options]
// for the resulting limits and the safe pattern for externally chosen formats.
//
// Example:
//
//	record := natsbroadcast.Options{
//		Token: "example",
//	}
//	text := fmt.Sprintf("%d", record) // A format error, but no token disclosure.
//	fmt.Println(text)
func (settings Options) Format(state fmt.State, verb rune) {
	var text string

	if verb == 'v' && state.Flag('#') {
		text = settings.GoString()
	} else {
		text = settings.String()
	}

	if verb == 'v' {
		verb = 's'
	}

	// fmt.Formatter has no error result; fmt owns the destination's write errors.
	_, _ = fmt.Fprintf(state, fmt.FormatString(state, verb), text)
}

// String formats settings with its secrets replaced by "[REDACTED]" when set,
// so %v and %+v never print them.
// URL userinfo is hidden, and formatting never mutates the record's URL slice.
//
// Example:
//
//	record := natsbroadcast.Options{
//		Token: "example",
//	}
//	safe := record.String()
//	fmt.Println(safe)
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats settings like [Options.String] for %#v.
// It also hides URL userinfo; the diagnostic representation is not serialization.
//
// Example:
//
//	record := natsbroadcast.Options{
//		Token: "example",
//	}
//	fmt.Printf("%#v\n", record)
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of settings.
// The record becomes a diagnostic string, not structured credential fields.
//
// Example:
//
//	record := natsbroadcast.Options{
//		Token: "example",
//	}
//	slog.Info("NATS settings", "settings", record)
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}
