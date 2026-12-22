# AsyncAPI documents

Use `arkoren.dev/core/asyncapi` to describe the messages your application sends
and receives without connecting to a broker or changing runtime behavior.
Install the package with `go get arkoren.dev/core` in your application module.

For application wiring, schema limits, and envelope examples, start with the
[AsyncAPI overview](../../cmd/arkoren/skills/arkoren/references/guides/asyncapi/overview.md).
The package does not include a viewer or enforce authentication or broker policy.

## Describe a protocol binding

Import `arkoren.dev/core/asyncapi`, then key each binding object by its protocol
name inside the `Bindings` map of the server, channel, message or operation:

```go
document := asyncapi.New("Events", "1", {
	Channels: {
		"invoices": {
			Address: "billing.invoices",
			Bindings: {
				"kafka": asyncapi.RawObject(`{"bindingVersion":"0.5.0"}`),
			},
		},
	},
})
data, err := document.JSON()
```

The document is one nested literal: `Servers`, `SecuritySchemes`, `Channels`
(with their `Messages`), `Send` and `Receive` are maps keyed by ID, so an ID can
never be declared twice, and lists such as `Messages` keep their order. Typed
envelopes for core queue jobs and broadcast topics come from `asyncapi.JSONJob`
and `asyncapi.JSONTopic`, assigned to `Message.Envelope`. A later literal passed
to `New` replaces the fields it sets; maps are replaced whole, not joined.

Here, `data` contains the detached document bytes to write or serve. The exported path is
`channels.invoices.bindings.kafka.bindingVersion`. Do not wrap the supplied
object in another `kafka` member. Protocol metadata is opaque: the package checks
JSON object syntax, not the protocol's complete binding specification.

## Export and serve safely

`New` captures its literals immediately, so editing them afterwards cannot
change the document. Invalid declarations, schema errors and graph failures are
deferred to `JSON` or `Handler`, and the first export caches validation success
or failure. Several invalid declarations report the one whose ID sorts first.
Mutating returned bytes cannot change the document.

Register `document.Handler()` explicitly on your router and apply your
application's access policy. The handler serves the cached JSON, returns export
errors before committing a response, and sends no body for HEAD. Schema defaults,
examples, annotations, and bindings do not validate runtime message instances.
Raw schemas use a self-contained Draft 7 subset with no reference resolution.

See the [AsyncAPI API reference](https://pkg.go.dev/arkoren.dev/core/asyncapi).
