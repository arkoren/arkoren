package router

import "net/http"

// Any registers a handler for all standard HTTP methods except TRACE and CONNECT.
// The operation is rendered once, not once per method; see [Router.Methods].
//
// Example:
//
//	routes.Any("/health", health, router.Operation{
//		Responses: {
//			http.StatusOK: {
//				Description: "Healthy",
//			},
//		},
//	})
func (router *Router) Any(pattern string, handler Handler, operations ...Operation) {
	router.Methods(allMethods, pattern, handler, operations...)
}

// Query registers a handler for QUERY using [Router.Method].
//
// Example:
//
//	routes.Query("/users", search, router.Operation{
//		Summary: "Search users",
//	})
func (router *Router) Query(pattern string, handler Handler, operations ...Operation) {
	router.Method("QUERY", pattern, handler, operations...)
}

// Get registers a handler for [http.MethodGet] using [Router.Method].
//
// Example:
//
//	routes.Get("/users", list, router.Operation{
//		Summary: "List users",
//	})
func (router *Router) Get(pattern string, handler Handler, operations ...Operation) {
	router.Method(http.MethodGet, pattern, handler, operations...)
}

// Head registers a handler for [http.MethodHead] using [Router.Method].
//
// Example:
//
//	routes.Head("/users", headers)
func (router *Router) Head(pattern string, handler Handler, operations ...Operation) {
	router.Method(http.MethodHead, pattern, handler, operations...)
}

// Post registers a handler for [http.MethodPost] using [Router.Method].
//
// Example:
//
//	routes.Post("/users", create)
func (router *Router) Post(pattern string, handler Handler, operations ...Operation) {
	router.Method(http.MethodPost, pattern, handler, operations...)
}

// Put registers a handler for [http.MethodPut] using [Router.Method].
//
// Example:
//
//	routes.Put("/users/{id}", replace)
func (router *Router) Put(pattern string, handler Handler, operations ...Operation) {
	router.Method(http.MethodPut, pattern, handler, operations...)
}

// Patch registers a handler for [http.MethodPatch] using [Router.Method].
//
// Example:
//
//	routes.Patch("/users/{id}", update)
func (router *Router) Patch(pattern string, handler Handler, operations ...Operation) {
	router.Method(http.MethodPatch, pattern, handler, operations...)
}

// Delete registers a handler for [http.MethodDelete] using [Router.Method].
//
// Example:
//
//	routes.Delete("/users/{id}", remove)
func (router *Router) Delete(pattern string, handler Handler, operations ...Operation) {
	router.Method(http.MethodDelete, pattern, handler, operations...)
}

// Connect registers a handler for [http.MethodConnect] using [Router.Method].
//
// Example:
//
//	routes.Connect("/tunnel", connect)
func (router *Router) Connect(pattern string, handler Handler, operations ...Operation) {
	router.Method(http.MethodConnect, pattern, handler, operations...)
}

// Options registers a handler for [http.MethodOptions] using [Router.Method].
//
// Example:
//
//	routes.Options("/users", options)
func (router *Router) Options(pattern string, handler Handler, operations ...Operation) {
	router.Method(http.MethodOptions, pattern, handler, operations...)
}

// Trace registers a handler for [http.MethodTrace] using [Router.Method].
//
// Example:
//
//	routes.Trace("/diagnostics", trace)
func (router *Router) Trace(pattern string, handler Handler, operations ...Operation) {
	router.Method(http.MethodTrace, pattern, handler, operations...)
}
