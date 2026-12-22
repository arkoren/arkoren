package crypto

import "arkoren.dev/core/service/telemetry"

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value, a list whole (see [options.Merge]).
//
// Example:
//
//	encrypter, err := crypto.New(current, {
//		Previous: {
//			previous,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = encrypter
type Options struct {
	// Previous lists decryption fallbacks in the order they are tried, for
	// moving between ciphers. [New] copies the interface slice but not the live
	// drivers, whose lifecycle the caller keeps owning, and rejects a nil entry
	// with [ErrInvalidDriver]. The list is complete: a later literal's list
	// replaces an earlier one, so join several sources with [slices.Concat]
	// before passing them. Empty means no fallbacks.
	Previous []Driver

	// Telemetry selects aggregate metrics without traces or events. Nil resolves
	// [telemetry.Default] per call; telemetry.New(nil) explicitly disables
	// metrics. The service stays shared.
	Telemetry *telemetry.Telemetry
}
