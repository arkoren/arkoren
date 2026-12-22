package certificate

import "time"

// RootOptions configures one [GenerateRoot] call. A later layer's non-zero
// field replaces the earlier one, so the zero value of a field means "not set"
// and selects the default.
//
// Example:
//
//	root, err := certificate.GenerateRoot("Example development", {
//		Validity: 365 * 24 * time.Hour,
//	})
//	if err != nil {
//		return err
//	}
//	_ = root.Bundle()
type RootOptions struct {
	// Validity is the root lifetime measured from generation time, not from its
	// backdated NotBefore. Zero selects 5*365 days; a positive duration must be
	// at least one second because X.509 encodes whole seconds. A negative or
	// subsecond duration makes generation fail with [ErrInvalid].
	Validity time.Duration
}

// ServerOptions configures one [GenerateServer] call. A later layer's non-zero
// field replaces the earlier one, so the zero value of a field means "not set"
// and selects the default.
//
// Example:
//
//	root, err := certificate.GenerateRoot("Example development")
//	if err != nil {
//		return err
//	}
//	leaf, err := certificate.GenerateServer(root, []string{"localhost"}, {
//		Validity: 24 * time.Hour,
//	})
//	if err != nil {
//		return err
//	}
//	_ = leaf
type ServerOptions struct {
	// Validity is the server lifetime from generation time. Zero selects 90
	// days, clamped to the issuer's remaining lifetime. An explicit positive
	// lifetime must be at least one second and must not exceed the issuer's
	// expiry. Negative and subsecond durations fail with [ErrInvalid].
	Validity time.Duration
}

// validValidity reports whether lifetime is zero (the default) or at least one
// second, the finest resolution X.509 can encode.
func validValidity(lifetime time.Duration) bool {
	return lifetime == 0 || lifetime >= time.Second
}
