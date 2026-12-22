// Package gcpsecret provides a Google Cloud Secret Manager [secret.Driver]. It
// accepts qualified resource names, or unqualified names when Options.Project
// supplies their project, and returns [secret.ErrNotFound] for missing secrets.
// Payloads are arbitrary bytes: text and binary values both round-trip.
// Constructors merge their [Options] layers in order before native client
// creation; later non-zero fields win.
// Stop closes native Secret Manager clients, including NewFrom clients; it is a
// no-op for SDK-shaped test doubles. Project qualifies unqualified secret names;
// fully qualified names retain their explicit project.
//
// New discards SDK request/response and credential logging, even when
// GOOGLE_SDK_GO_LOGGING_LEVEL enables ambient debug logging. It preserves the
// native ADC chain and construction context. NewFrom retains the supplied
// client's logging policy without modification; configure a discard SDK logger
// before wrapping a native client to prevent secret payloads from reaching logs.
//
// Example:
//
//	driver, err := gcpsecret.New(ctx, {
//		Project: "example-project",
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
package gcpsecret
