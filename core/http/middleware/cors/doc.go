// Package cors grants browser access to cross-origin responses. It is not
// authentication or CSRF protection: requests without CORS permission still run
// the next handler, but do not receive access-control response headers.
//
// The default permits any origin without credentials. Configure explicit bare
// ASCII origins before enabling credentials. Invalid origins, host patterns, or
// wildcard-plus-credentials policies panic when the middleware is built.
// Nil allow lists receive defaults; nonnil empty lists stay empty, and the last
// literal that sets a list wins even when it is empty. A zero MaxAge is five
// minutes, exactly -1 omits the preflight cache header and positive values round
// down to seconds.
//
// Example:
//
//	routes := router.New()
//	routes.Use(cors.Middleware({
//		AllowedOrigins: {
//			"https://app.example.com",
//		},
//		AllowCredentials: true,
//	}))
package cors
