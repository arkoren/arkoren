package telemetry

import (
	"cmp"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/telemetry/internal/httptrack"
)

// MiddlewareOptions configures [Middleware] and [Telemetry.Middleware]. Every
// field is optional and its zero value is the default, which keeps inbound
// trace headers untrusted. When several literals are given, each non-zero field
// of a later one replaces the earlier value (see [options.Merge]); a field
// cannot be reset to zero by a later literal.
//
// Example:
//
//	routes.Use(telemetry.Middleware({
//		TraceHeader: "X-Trace-ID",
//	}))
type MiddlewareOptions struct {
	// DisableTraceResponse stops the middleware from setting the W3C
	// traceresponse header on responses. False, the default, sets it.
	DisableTraceResponse bool

	// TraceHeader names an extra response header that carries the trace ID,
	// such as "X-Trace-ID". Empty, the default, sets no extra header.
	TraceHeader string

	// ProblemKey is the RFC 9457 problem extension member that carries the
	// trace ID on error responses. Empty selects [DefaultProblemKey]; set
	// DisableProblemKey to omit the member.
	ProblemKey string

	// DisableProblemKey omits the trace ID from problem responses, whatever
	// ProblemKey says. False, the default, adds it.
	DisableProblemKey bool

	// TrustRemote decides, per request, whether the caller's trace context
	// (traceparent, baggage, and whatever else the driver's propagator reads)
	// is extracted and used as the parent of the server span. When it returns
	// false the request starts a new root span, so a browser or any other
	// untrusted client can neither join a trace it does not own nor inject
	// baggage into the application's outgoing calls. Nil, the default, trusts
	// no one ([TrustNone]), even loopback and private peers. See [TrustAll],
	// [TrustInternal] and TrustedNetworks for the other policies. The
	// predicate is stored, not called during construction.
	TrustRemote func(*http.Request) bool

	// TrustedNetworks trusts requests whose RemoteAddr lies in one of the
	// prefixes and no others. IPv4-mapped IPv6 addresses match as IPv4.
	// X-Forwarded-For is never consulted. A trusted proxy must strip untrusted
	// incoming context: its address alone does not make browser-supplied
	// headers trustworthy. Empty, the default, adds no restriction of its own.
	// Construction copies the prefixes.
	//
	// TrustRemote and TrustedNetworks combine as an intersection: when both
	// are set, a request is trusted only if the predicate accepts it and its
	// address lies in a listed network. Setting both is therefore never more
	// permissive than either alone, and setting neither trusts nobody.
	TrustedNetworks []netip.Prefix
}

// newMiddlewareSettings merges layers and resolves the defaults. The returned
// TrustRemote is the single predicate the middleware calls: [TrustNone] without
// any trust setting, the one that is set, or both combined as an intersection.
// ProblemKey is empty only when the member is disabled. The prefixes are
// copied by [options.Merge], so editing a caller's slice afterwards changes
// nothing.
func newMiddlewareSettings(layers []MiddlewareOptions) MiddlewareOptions {
	settings := options.Merge(layers)

	switch {
	case settings.DisableProblemKey:
		settings.ProblemKey = ""
	default:
		settings.ProblemKey = cmp.Or(settings.ProblemKey, DefaultProblemKey)
	}

	networks := settings.TrustedNetworks
	trust := settings.TrustRemote

	switch {
	case trust == nil && len(networks) == 0:
		settings.TrustRemote = TrustNone
	case len(networks) == 0:
	case trust == nil:
		settings.TrustRemote = trustNetworks(networks)
	default:
		inNetworks := trustNetworks(networks)
		settings.TrustRemote = func(request *http.Request) bool {
			return inNetworks(request) && trust(request)
		}
	}

	return settings
}

// trustNetworks returns the predicate that trusts requests whose peer address
// lies in one of prefixes. It reads only RemoteAddr.
func trustNetworks(prefixes []netip.Prefix) func(*http.Request) bool {
	return func(request *http.Request) bool {
		addr, ok := httptrack.RemoteIP(request)

		return ok && slices.ContainsFunc(prefixes, func(prefix netip.Prefix) bool {
			return prefix.Contains(addr)
		})
	}
}

// TransportOptions configures [Transport] and [Telemetry.Transport]. Every
// field is optional and its zero value is the default, which injects trace
// context only into internal destinations. Spans and metrics are recorded for
// every request whatever these fields say. When several literals are given,
// each non-zero field of a later one replaces the earlier value (see
// [options.Merge]).
//
// Example:
//
//	client := &http.Client{
//		Transport: telemetry.Transport(nil, {
//			PropagationHosts: {
//				"*.example.com",
//			},
//		}),
//	}
type TransportOptions struct {
	// Propagation decides, per outgoing request, whether the driver's
	// propagation headers (traceparent, baggage, ...) are injected. Trace
	// context and baggage can carry data meant for your own services, so nil,
	// the default, is [PropagateInternal]: inject only into internal
	// destinations and never leak to third parties. See [PropagateAll] and
	// [PropagateNone]. The predicate is stored, not called during
	// construction.
	Propagation func(*http.Request) bool

	// PropagationHosts names external hosts that also receive trace context,
	// besides the internal destinations of [PropagateInternal]. A host is an
	// exact name such as "api.partner.com" or a wildcard such as
	// "*.example.com", which matches any subdomain but not "example.com"
	// itself. Matching ignores case and port. Empty, the default, names none.
	// Construction copies and lowercases the list.
	//
	// Propagation and PropagationHosts combine as an intersection: when both
	// are set, context is injected only if Propagation accepts the request and
	// the destination is internal or listed. Setting both is therefore never
	// more permissive than either alone; to inject everywhere, set only
	// [PropagateAll].
	PropagationHosts []string
}

// newPropagation merges layers and returns the predicate the transport calls:
// [PropagateInternal] by default, the Propagation predicate alone, the
// internal-or-listed hosts alone, or their intersection (see
// [TransportOptions]).
func newPropagation(layers []TransportOptions) func(*http.Request) bool {
	settings := options.Merge(layers)
	propagate := settings.Propagation
	hosts := settings.PropagationHosts

	if len(hosts) == 0 {
		if propagate == nil {
			return PropagateInternal
		}

		return propagate
	}

	for index, host := range hosts {
		hosts[index] = strings.ToLower(host)
	}

	listed := func(request *http.Request) bool {
		return PropagateInternal(request) ||
			httptrack.MatchHost(httptrack.NormalizeHost(request.URL.Hostname()), hosts)
	}

	if propagate == nil {
		return listed
	}

	return func(request *http.Request) bool {
		return propagate(request) && listed(request)
	}
}
