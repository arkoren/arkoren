package secret

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	secrets := secret.New(driver, {
//		Events: bus,
//	})
//	if _, err := secrets.Put(ctx, "api-token", []byte(token)); err != nil {
//		return err
//	}
type Options struct {
	// Telemetry is the service receiving operation spans and metrics. Nil
	// follows telemetry.Default on each call, including changes after
	// construction. The service is shared, not copied or started by the store.
	Telemetry *telemetry.Telemetry

	// Events is the bus receiving MutationSucceeded and MutationFailed. Nil,
	// the default, disables notifications. Publication is synchronous and best
	// effort; listener failures cannot change the operation's result. The bus
	// is shared.
	Events *event.Bus

	// Bindings resolves binding definitions (see [NewBinding]) to references at
	// each Get. The lookup receives the binding key, for example
	// "DATABASE_PASSWORD", and returns the reference to read, for example
	// "aws:prod/db", with false when the key is unset. Applications normally
	// pass os.LookupEnv, so deployments choose which backend holds each secret
	// without code changes. The lookup is called on every Get, so it may reflect
	// a changing source; it must be safe for concurrent use. Nil, the default,
	// leaves every binding unbound and Get fails with [ErrUnbound]; there are no
	// default references. The function is shared, not copied.
	Bindings func(string) (string, bool)
}
