package telemetry_test

import (
	"encoding/json/v2"
	"net/http"
	"net/netip"
	"testing"

	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

// trustedFrom reports whether a request from remote with a traceparent joins
// that trace under the middleware options layers.
func trustedFrom(t *testing.T, remote string, layers ...telemetry.MiddlewareOptions) bool {
	t.Helper()

	fake := telemetrytest.New()
	app := newRouter(fake.Telemetry(t).Middleware(layers...))

	recordFrom(app, remote, "/users/7", "Traceparent", remoteTraceparent)

	span, found := fake.Span("GET /users/{id}")

	if !found {
		t.Fatalf("no server span for %s", remote)
	}

	return span.Context.TraceID.String() == remoteTraceID
}

// TestMiddlewareZeroOptionsTrustNoRemote checks that no literal, an empty one
// and a literal with only unrelated fields never trust incoming trace headers,
// whatever the peer address.
func TestMiddlewareZeroOptionsTrustNoRemote(t *testing.T) {
	t.Parallel()

	for _, remote := range []string{"127.0.0.1:1", "10.0.0.1:1", "203.0.113.9:1"} {
		if trustedFrom(t, remote) || trustedFrom(t, remote, telemetry.MiddlewareOptions{}) ||
			trustedFrom(t, remote, telemetry.MiddlewareOptions{
				TraceHeader: "X-Trace-ID",
			}) {
			t.Errorf("%s: zero options trusted remote context", remote)
		}
	}
}

// TestMiddlewareTrustedNetworksAloneTrustsOnlyListed checks that a network list
// without a predicate trusts exactly its prefixes.
func TestMiddlewareTrustedNetworksAloneTrustsOnlyListed(t *testing.T) {
	t.Parallel()

	options := telemetry.MiddlewareOptions{
		TrustedNetworks: []netip.Prefix{
			netip.MustParsePrefix("203.0.113.0/24"),
		},
	}

	if !trustedFrom(t, "203.0.113.9:1", options) || trustedFrom(t, "10.0.0.1:1", options) {
		t.Fatal("TrustedNetworks alone must trust only its prefixes")
	}
}

// TestMiddlewareTrustRemoteAndNetworksIntersect checks the documented meaning of
// setting both: a request is trusted only when the predicate accepts it and its
// address is listed, so the result is never more permissive than either alone.
func TestMiddlewareTrustRemoteAndNetworksIntersect(t *testing.T) {
	t.Parallel()

	options := telemetry.MiddlewareOptions{
		TrustRemote: func(request *http.Request) bool {
			return request.Header.Get("X-Mesh") == "1"
		},
		TrustedNetworks: []netip.Prefix{
			netip.MustParsePrefix("10.0.0.0/8"),
		},
	}

	for _, tc := range []struct {
		remote string
		mesh   string
		want   bool
	}{
		{
			remote: "10.0.0.1:1",
			mesh:   "1",
			want:   true,
		},
		{
			remote: "10.0.0.1:1",
			mesh:   "0",
			want:   false,
		},
		{
			remote: "203.0.113.9:1",
			mesh:   "1",
			want:   false,
		},
		{
			remote: "203.0.113.9:1",
			mesh:   "0",
			want:   false,
		},
	} {
		fake := telemetrytest.New()
		app := newRouter(fake.Telemetry(t).Middleware(options))

		recordFrom(app, tc.remote, "/users/7", "Traceparent", remoteTraceparent, "X-Mesh", tc.mesh)

		requireTrace(t, fake, tc.want, tc.remote+" mesh="+tc.mesh)
	}
}

// TestMiddlewareTrustAllWithNetworksStaysRestricted checks that TrustAll cannot
// widen a network list.
func TestMiddlewareTrustAllWithNetworksStaysRestricted(t *testing.T) {
	t.Parallel()

	options := telemetry.MiddlewareOptions{
		TrustRemote: telemetry.TrustAll,
		TrustedNetworks: []netip.Prefix{
			netip.MustParsePrefix("10.0.0.0/8"),
		},
	}

	if trustedFrom(t, "203.0.113.9:1", options) || !trustedFrom(t, "10.1.2.3:1", options) {
		t.Fatal("TrustAll widened TrustedNetworks")
	}
}

// TestMiddlewareTrustedNetworksCopiesInput checks that editing the caller's
// slice after construction cannot change who is trusted.
func TestMiddlewareTrustedNetworksCopiesInput(t *testing.T) {
	t.Parallel()

	prefixes := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
	}
	fake := telemetrytest.New()
	app := newRouter(fake.Telemetry(t).Middleware({
		TrustedNetworks: prefixes,
	}))
	prefixes[0] = netip.MustParsePrefix("203.0.113.0/24")

	recordFrom(app, "203.0.113.9:1", "/users/7", "Traceparent", remoteTraceparent)

	requireTrace(t, fake, false, "edited prefix")
}

// TestMiddlewareLaterTrustedNetworksReplaceEarlier checks the layering rule:
// lists are replaced whole.
func TestMiddlewareLaterTrustedNetworksReplaceEarlier(t *testing.T) {
	t.Parallel()

	first := telemetry.MiddlewareOptions{
		TrustedNetworks: []netip.Prefix{
			netip.MustParsePrefix("10.0.0.0/8"),
		},
	}
	second := telemetry.MiddlewareOptions{
		TrustedNetworks: []netip.Prefix{
			netip.MustParsePrefix("203.0.113.0/24"),
		},
	}

	if trustedFrom(t, "10.0.0.1:1", first, second) || !trustedFrom(t, "203.0.113.9:1", first, second) {
		t.Fatal("later network list was joined with the earlier one")
	}
}

// TestMiddlewareProblemKeyDefaultAndDisable checks that an empty ProblemKey
// selects the default member and DisableProblemKey omits it.
func TestMiddlewareProblemKeyDefaultAndDisable(t *testing.T) {
	t.Parallel()

	instance := telemetrytest.New().Telemetry(t)
	withKey := recordGet(newRouter(instance.Middleware({})), "/bad")
	withoutKey := recordGet(newRouter(instance.Middleware({
		ProblemKey:        "custom",
		DisableProblemKey: true,
	})), "/bad")

	if !bodyHasMember(t, withKey, telemetry.DefaultProblemKey) {
		t.Fatal("default problem key missing")
	}

	var body map[string]any

	if err := json.UnmarshalRead(withoutKey.Body, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	if body[telemetry.DefaultProblemKey] != nil || body["custom"] != nil {
		t.Fatal("DisableProblemKey did not omit the member")
	}
}

// TestTransportZeroOptionsPropagateInternalOnly checks that no literal, an empty
// one and an empty host list inject only into internal destinations.
func TestTransportZeroOptionsPropagateInternalOnly(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]telemetry.TransportOptions{
		nil,
		{
			{},
		},
		{
			{
				PropagationHosts: []string{},
			},
		},
	} {
		if !propagates(t, "http://users/x", layers...) || propagates(t, "https://api.example.com/x", layers...) {
			t.Errorf("layers %v changed the internal-only default", layers)
		}
	}
}

// TestTransportPropagationAndHostsIntersect checks the documented meaning of
// setting both: context is injected only when the predicate accepts the request
// and the destination is internal or listed, never more than either alone.
func TestTransportPropagationAndHostsIntersect(t *testing.T) {
	t.Parallel()

	options := telemetry.TransportOptions{
		Propagation: func(request *http.Request) bool {
			return request.URL.Path == "/ok"
		},
		PropagationHosts: []string{
			"*.example.com",
		},
	}

	for target, want := range map[string]bool{
		"https://a.example.com/ok":   true,
		"https://a.example.com/no":   false,
		"https://other.test/ok":      false,
		"http://users/ok":            true,
		"http://users/no":            false,
		"https://other.test/no":      false,
		"https://example.com/ok":     false,
		"https://A.EXAMPLE.COM/ok":   true,
		"https://a.example.com:1/ok": true,
	} {
		if got := propagates(t, target, options); got != want {
			t.Errorf("%s: propagated = %v, want %v", target, got, want)
		}
	}
}

// TestTransportPropagateAllWithHostsStaysRestricted checks that PropagateAll
// cannot widen a host list.
func TestTransportPropagateAllWithHostsStaysRestricted(t *testing.T) {
	t.Parallel()

	options := telemetry.TransportOptions{
		Propagation: telemetry.PropagateAll,
		PropagationHosts: []string{
			"api.partner.com",
		},
	}

	if propagates(t, "https://evil.test/x", options) || !propagates(t, "https://api.partner.com/x", options) {
		t.Fatal("PropagateAll widened PropagationHosts")
	}
}

// TestTransportPropagationHostsCopiesInput checks that editing the caller's
// slice after construction cannot change the destinations.
func TestTransportPropagationHostsCopiesInput(t *testing.T) {
	t.Parallel()

	hosts := []string{
		"API.PARTNER.COM",
	}
	fake := telemetrytest.New()
	instance := fake.Telemetry(t)
	recorder := &transportRecorder{}
	client := &http.Client{
		Transport: instance.Transport(recorder, {
			PropagationHosts: hosts,
		}),
	}
	hosts[0] = "changed.example.com"

	for target, want := range map[string]bool{
		"https://api.partner.com/x":     true,
		"https://changed.example.com/x": false,
	} {
		ctx, parent := instance.Tracer("test").Start(t.Context(), "parent")
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)

		if err != nil {
			t.Fatal(err)
		}

		get(t, client, request)
		parent.End()

		if got := recorder.header.Get("Traceparent") != ""; got != want {
			t.Errorf("%s: propagated = %v, want %v", target, got, want)
		}
	}

	if hosts[0] != "changed.example.com" {
		t.Fatal("construction wrote into the caller's slice")
	}
}

// bodyHasMember reports whether the JSON body of response has a top-level
// member called name.
func bodyHasMember(t *testing.T, response *http.Response, name string) bool {
	t.Helper()

	var body map[string]any

	if err := json.UnmarshalRead(response.Body, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	_, found := body[name]

	return found
}
