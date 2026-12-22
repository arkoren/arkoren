# CORS

When a browser frontend uses a different origin from your API, it needs
permission to read the API's responses. `arkoren.dev/core/http/middleware/cors`
sets those Cross-Origin Resource Sharing headers. On an existing `r` router,
allow credentialed requests from one frontend:

```go
r.Use(cors.Middleware({
	AllowedOrigins: {
		"https://app.example",
	},
	AllowCredentials: true,
}))
```

Without a literal, `Middleware()` allows any origin without credentials.
Use explicit trusted origins with credentials. CORS does not replace
[CSRF protection](../csrf/README.md) for cookie-authenticated routes.

Configure bare ASCII origins with a scheme, hostname, and optional numeric port
from 0 through 65535. Use punycode for international hostnames. Paths, userinfo,
query or fragment delimiters, and subdomain patterns such as `https://*.example`
are rejected. Invalid origins and any `"*"` entry combined with credentials panic
when the middleware is built; a later literal can replace an intermediate origin list.
Use the browser's origin spelling. Matching lowercases configured origins but
does not perform full browser URL canonicalization or remove default ports.

A nil allow list receives defaults. To grant no origins, use a nonnil empty list:
`AllowedOrigins: {}`. This also remains valid with credentials, and the last literal
that sets a list wins even when it is empty. A zero `MaxAge` is five minutes; exactly `-1`
omits the preflight cache header and any other negative value keeps five minutes. Positive
durations round down to whole seconds without widening the configured duration.
