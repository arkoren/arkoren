package secretmux

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"arkoren.dev/core/service/secret"
)

// ErrInvalidConfig identifies a construction failure of [New]: no sources, an
// empty scheme, a scheme containing a colon or a nil driver. The wrapping error names the offending scheme and never a reference.
//
// Example:
//
//	_, err := secretmux.New()
//	if errors.Is(err, secretmux.ErrInvalidConfig) {
//		// Register at least one source.
//	}
var ErrInvalidConfig = errors.New("secretmux: invalid config")

// Options configures [New].
//
// Example:
//
//	sources, err := secretmux.New({
//		Sources: map[string]secret.Driver{
//			"file": filesecret.New(),
//			"env":  envsecret.New(os.LookupEnv),
//		},
//	})
type Options struct {
	// Sources maps each routing scheme to the driver serving it. The scheme is
	// matched exactly (case-sensitively) against the text before the first
	// colon of a reference. Every scheme must be nonempty and contain no colon,
	// and every driver must be non-nil; [New] reports violations as
	// [ErrInvalidConfig], and an empty map as no sources. The drivers are
	// shared, not copied, and their lifecycle (Start, Stop, Ping) stays with
	// the caller. A later literal replaces the whole map rather than adding to
	// it; combine maps with maps.Copy before passing them.
	Sources map[string]secret.Driver
}

// validate checks sources and returns the routing table. It reports the first
// problem in scheme order so the error does not depend on map iteration.
func validate(sources map[string]secret.Driver) (map[string]secret.Driver, error) {
	if len(sources) == 0 {
		return nil, fmt.Errorf("%w: no sources registered", ErrInvalidConfig)
	}

	for _, scheme := range slices.Sorted(maps.Keys(sources)) {
		switch {
		case scheme == "":
			return nil, fmt.Errorf("%w: empty scheme", ErrInvalidConfig)
		case strings.Contains(scheme, ":"):
			return nil, fmt.Errorf("%w: scheme %q contains a colon", ErrInvalidConfig, scheme)
		case sources[scheme] == nil:
			return nil, fmt.Errorf("%w: scheme %q has a nil driver", ErrInvalidConfig, scheme)
		}
	}

	return sources, nil
}

// schemes returns the registered schemes in sorted order, joined for error
// messages.
func schemes(routes map[string]secret.Driver) string {
	return strings.Join(slices.Sorted(maps.Keys(routes)), ", ")
}
