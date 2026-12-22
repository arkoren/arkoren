package locale

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"arkoren.dev/foundation/problem"
	"arkoren.dev/foundation/validate"
)

const (
	// fallbackLocale is the default locale when the catalog names none.
	fallbackLocale = "en"

	// headerVary lists the request headers a response depends on.
	headerVary = "Vary"

	// headerAcceptLanguage carries the client language preferences.
	headerAcceptLanguage = "Accept-Language"

	// headerContentLanguage reports the language of the response.
	headerContentLanguage = "Content-Language"

	// headerCookie is added to Vary when a cookie selects the locale.
	headerCookie = "Cookie"
)

// FromContext returns the locale stored by [Middleware], or an empty string when
// the context has none. It preserves the catalog key for translation lookup;
// Content-Language instead trims whitespace and replaces underscores with "-".
//
// Example:
//
//	tag := locale.FromContext(request.Context())
//	fmt.Println(tag)
func FromContext(ctx context.Context) string {
	tag, _ := validate.LocaleFromContext(ctx)

	return tag
}

// setHeaders writes Content-Language and Vary to the response and to the
// problem response context, creating the context when absent.
func setHeaders(ctx context.Context, writer http.ResponseWriter, tag, cookie string) context.Context {
	tag = strings.ReplaceAll(strings.TrimSpace(tag), "_", "-")
	header := writer.Header()
	header.Set(headerContentLanguage, tag)
	addVary(header, headerAcceptLanguage)

	if cookie != "" {
		addVary(header, headerCookie)
	}

	responseContext, ok := problem.FromContext(ctx)

	if !ok {
		responseContext = problem.NewResponseContext()
		ctx = problem.NewContext(ctx, responseContext)
	}

	responseContext.SetHeader(headerContentLanguage, tag)

	known := responseContext.Headers().Values(headerVary)

	for _, value := range header.Values(headerVary) {
		if !slices.Contains(known, value) {
			responseContext.AddHeader(headerVary, value)
		}
	}

	return ctx
}

// addVary adds value to the Vary header unless it is already listed.
func addVary(header http.Header, value string) {
	for _, existing := range header.Values(headerVary) {
		for part := range strings.SplitSeq(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(part), value) {
				return
			}
		}
	}

	header.Add(headerVary, value)
}
