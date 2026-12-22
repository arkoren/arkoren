package application

import (
	"errors"

	"arkoren.dev/core/application/internal/health"
	"arkoren.dev/core/application/internal/lifecycle"
)

var (
	// ErrInvalidPhase reports an operation outside its lifecycle phase.
	// Lifecycle methods return it wrapped; invalid composer registration panics
	// with a wrapping error instead. Use errors.Is rather than string matching.
	//
	//
	//	if err := app.Start(ctx); err != nil {
	//		if errors.Is(err, application.ErrInvalidPhase) {
	//			return fmt.Errorf("startup requires a new application: %w", err)
	//		}
	//		return err
	//	}
	ErrInvalidPhase = lifecycle.ErrInvalidPhase

	// ErrNilFunc reports a registration without a function.
	// Composer registration panics with a wrapping error for nil callbacks or
	// empty check names; it is programmer misuse, not a runtime retry signal.
	//
	// Example: matched := errors.Is(registrationError, application.ErrNilFunc); fmt.Println(matched)
	ErrNilFunc = lifecycle.ErrNilFunc

	// ErrDuplicateCheck reports a health check registered under a name that
	// is already taken.
	// Composer.Check panics with a wrapping error before appending the duplicate.
	//
	// Example: matched := errors.Is(registrationError, application.ErrDuplicateCheck); fmt.Println(matched)
	ErrDuplicateCheck = health.ErrDuplicateCheck

	// ErrNilApplication reports a root provider passed to [Run] or [Start] that
	// built a nil *Application. Both return it wrapped, so use errors.Is.
	//
	// Example: matched := errors.Is(err, application.ErrNilApplication); fmt.Println(matched)
	ErrNilApplication = errors.New("nil application")

	// ErrProviderCycle reports a [Provider] used again while its own build
	// function was still running. Composer.Use panics with a wrapping error whose
	// message names the chain of provider value types. Composer.App panics with
	// it while the root application of [Run] or [Start] is still being built.
	//
	// Example: matched := errors.Is(recoveredPanic, application.ErrProviderCycle); fmt.Println(matched)
	ErrProviderCycle = errors.New("provider cycle")
)
