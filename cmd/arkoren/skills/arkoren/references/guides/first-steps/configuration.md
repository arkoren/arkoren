---
title: Configuration
description: Translate application settings into component arguments and options literals while preserving defaults and ownership.
order: 40
summary:
  - Separate required constructor arguments from optional settings in an options literal.
  - Preserve defaults and reuse named option values with explicit local overrides.
  - Read and validate application settings before passing them to components.
  - Distinguish copied settings from shared clients and lifecycle validation.
---

# Configuration

Your application decides where settings come from; Arkoren components receive
the values they need when you construct them. Required dependencies and settings
are constructor arguments. Optional settings go in a trailing **options
literal**, described in [Options Literals](../core-concepts/facades-and-drivers.md#options-literals).

Keep environment and file formats in your application rather than decoding them
into package-internal settings. This lets your deployment configuration stay
stable as you change components or drivers.

## Component Construction

With an existing HTTP handler named `handler`, construct a server using its
defaults. Import `arkoren.dev/core/http/server`:

```go
listener := server.New(handler)
```

The handler is a required dependency. Construction does not bind a socket;
`Start` opens the listener. The generated project registers that startup and
cleanup in `internal/bootstrap/server.go`.

To select a loopback address, set only that field:

```go
listener := server.New(handler, {
	Addr: "127.0.0.1:9090",
})
```

These are alternative constructions, not consecutive declarations. The literal
changes the address without replacing the server's other defaults. The server
copies its settings at construction, so editing a retained `server.Options` value
afterwards does not change it.

Required arguments can also be settings with no safe default, such as a validated
signing key or a database connection string. Their validation and provisioning
belong to the relevant [key](../keys/overview.md) or
[driver guide](../database/drivers.md), not an optional literal.

## Preserving Defaults

Omit settings you do not need to change. For example, the server's default header
read timeout is 10 seconds; changing its address leaves that timeout in place.
Its default address is `:8080`, which listens on all interfaces, not only loopback.
Defaults are not a substitute for application security policy.

Zero and empty values are package-specific. The server restores its default for
an empty address or zero timeout. Its negative write timeout disables the write
deadline; that exception is useful for streaming but should not be applied to
ordinary endpoints without a reason. Other components document their own
meaning for zero, `-1` and `Disable` fields.

Do not copy every documented default into your literal or assume every list
field appends. Check the field's contract when replacing lists or disabling
protection.

## Shared Policies

When several listeners need the same header deadline, give that policy a name as
a `server.Options` value. Import `time` for the duration:

```go
headers := server.Options{
	ReadHeaderTimeout: 5 * time.Second,
}
```

Pass the policy, then add the settings specific to this listener:

```go
listener := server.New(handler, headers, {
	Addr: "127.0.0.1:9090",
})
```

The literals merge in argument order and a later non-zero field replaces an
earlier one. Use the options type belonging to the constructor's role; a server
policy cannot configure a cache or queue consumer. Several policies also work as
a slice passed with `policies...`. To omit optional policies, omit the arguments
or expand an empty slice. Do not mutate a policy variable concurrently with
construction.

## Environment Settings

Read values beside the code that constructs their consumer. In the generated
`internal/bootstrap/listener.go`, the existing `Listen` function imports `os` and
constructs its listener with:

```go
listener := server.New(handler, {
	Addr: os.Getenv("HTTP_ADDR"),
})
```

`Listen` reads `HTTP_ADDR` when composition runs it. Empty or unset values
preserve `:8080`.
Later environment changes do not reconfigure that listener.

The application's own settings follow the same rule. Declare the application as
a provider, read the environment inside it, and take handles such as a log
handler or telemetry from ordinary providers with `compose.Use`. With your own
`LogHandler` provider, whose value is a `func(slog.Leveler) slog.Handler`
factory, and `Telemetry` provider, whose value is a `*telemetry.Telemetry`:

```go
var App = application.Provide(func(compose *application.Composer) *application.Application {
	return application.New({
		Name:       "shop",
		Debug:      os.Getenv("APP_DEBUG") == "true",
		LogHandler: compose.Use(LogHandler),
		Telemetry:  compose.Use(Telemetry),
	})
})
```

The process entry point then builds and runs it with
`application.Run(ctx, App, Compose)`, as
[Composition](../application/composition.md#build-the-application-from-a-provider)
describes.

Core packages do not load your application environment or files. The starter's
executable separately imports `godotenv/autoload`, which reads `.env` during
initialization without overriding process environment values. Its loading errors
are ignored, so validate required settings explicitly rather than treating a
present `.env` as proof of valid configuration.

For example, if you add a required service credential, reject a missing value in
your application's loader before constructing the client. In a function returning
an error, with `errors` and `os` imported:

```go
token := os.Getenv("REPORTS_TOKEN")
if token == "" {
	return errors.New("REPORTS_TOKEN is required")
}
```

Do not log the token or include it in the error. This validation establishes
presence, not authorization or remote reachability. A driver's documented startup
or first operation establishes those later conditions.

## Typed Settings

Extract a loader when several components share values or parsing becomes
substantial. Keep its result application-owned. For example, a server loader
could return this type from your own `internal/settings` package:

```go
type HTTP struct {
	Addr            string
	ShutdownTimeout time.Duration
}
```

Import `time` in that package. Begin with a zero `ShutdownTimeout`, preserving the
server's default, and parse an override only when it is present. Inside a loader
returning `(HTTP, error)`, use `errors`, `os`, and `time`:

```go
cfg := HTTP{Addr: os.Getenv("HTTP_ADDR")}
if value := os.Getenv("HTTP_SHUTDOWN_TIMEOUT"); value != "" {
	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return HTTP{}, errors.New("HTTP_SHUTDOWN_TIMEOUT must be a positive duration")
	}
	cfg.ShutdownTimeout = timeout
}
```

This application policy permits positive overrides such as `20s`; it rejects
malformed, zero, or negative input rather than silently changing shutdown behavior.
Return `cfg, nil` after any other application checks. The fragments show the
loader's type and parsing branch, not a complete loader implementation.

After checking the loader's error, translate its result into component settings
where you construct the server:

```go
listener := server.New(handler, {
	Addr:            cfg.Addr,
	ShutdownTimeout: cfg.ShutdownTimeout,
})
```

An absent override leaves the server's 15-second drain default intact. Keep your
JSON/YAML schema or environment variable names on `HTTP` and its loader, not on
an Arkoren reporting snapshot. Components that expose `Config()` do not thereby
accept that record as constructor input.

## Validation Boundaries

Check each constructor's contract rather than assuming every mistake becomes a
returned error at construction. Some constructors return configuration errors;
some middleware constructors panic for invalid code-authored policy; reusable
definitions can retain domain errors until registration or use. Network and TLS
failures can appear during startup. A successful constructor does not establish
that a backend is reachable.

Construction copies owned settings, not every object reachable from them. Clients, service pointers, functions, captures, and native TLS
configuration can remain shared. Finish their setup before concurrent use.
Before wrapping a native client with `NewFrom`, read the driver's ownership rules:
wrapping does not necessarily mean borrowing, and `Stop` can close that client.

For startup and cleanup ownership, continue with
[Lifecycle and Ownership](../application/lifecycle-and-ownership.md). The
[`server` API reference](https://pkg.go.dev/arkoren.dev/core/http/server)
documents the defaults and options used here.
