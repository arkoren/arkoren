package locale

import (
	"maps"

	"arkoren.dev/core/options"
	"arkoren.dev/foundation/validate"
)

// Options configures [Middleware]. Every field is optional. When several
// literals are passed, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]); a nonzero Catalog replaces the earlier catalog
// whole. The middleware keeps its own copy of the catalog maps.
//
// Example:
//
//	r := router.New()
//	r.Use(locale.Middleware({
//		QueryParam: "lang",
//		Cookie:     "language",
//	}))
type Options struct {
	// Catalog holds the supported locales, which are its Locales keys, and the
	// default locale. The default, the zero Catalog, is the built-in English
	// messages with default "en"; a catalog cannot be spelled as explicitly
	// empty. An empty Default of a nonzero catalog falls back to "en". Keys and
	// a nonempty Default must have language-tag shape: one to eight ASCII
	// letters, followed by optional one-to-eight-character alphanumeric
	// subtags. Matching ignores case, surrounding whitespace, and the
	// distinction between "_" and "-". Two keys with the same normalized
	// spelling are ambiguous and panic when the middleware is built, as do
	// invalid tags. Message maps are copied.
	Catalog validate.Catalog

	// QueryParam names a query parameter that selects the locale and wins over
	// every other source. The default, empty, disables it.
	QueryParam string

	// Cookie names a cookie that selects the locale when the query parameter is
	// absent or unsupported. The default, empty, disables it. A nonempty name
	// must pass net/http.Cookie.Valid; [Middleware] panics for an invalid name.
	// This middleware never writes cookies and has no cookie lifetime setting.
	Cookie string
}

// complete merges layers, defaults a zero catalog to English and detaches the
// catalog maps from the caller.
func complete(layers []Options) Options {
	settings := options.Merge(layers)

	if settings.Catalog.Default == "" && len(settings.Catalog.Locales) == 0 {
		settings.Catalog = validate.Catalog{
			Default: fallbackLocale,
			Locales: map[string]validate.Messages{
				fallbackLocale: validate.English(),
			},
		}
	}

	settings.Catalog = cloneCatalog(settings.Catalog)

	return settings
}

// cloneCatalog detaches the locale index and each message map. Message strings
// are immutable; copying both map layers fixes the middleware's translations
// without taking ownership of the caller's mutable catalog.
func cloneCatalog(catalog validate.Catalog) validate.Catalog {
	catalog.Locales = maps.Clone(catalog.Locales)

	for locale, messages := range catalog.Locales {
		catalog.Locales[locale] = maps.Clone(messages)
	}

	return catalog
}
