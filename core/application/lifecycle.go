package application

import (
	"context"
	"fmt"
	"time"

	"arkoren.dev/core/application/internal/lifecycle"
)

// startTelemetry starts configured telemetry after successful composition and
// before Starting listeners and user Startup callbacks. Cancellation prevents
// admission; driver panics retain startup's lifecycle panic-to-error contract.
func (application *Application) startTelemetry(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !application.telemetryConfigured {
		return nil
	}

	return lifecycle.Protect(func() error {
		return application.telemetry.Start(ctx, application.setup)
	})
}

// shutdownTelemetry shuts telemetry down. It runs outside the hook list,
// after the final lifecycle log and event, so that those and every stop
// hook's telemetry are still exported. It gets the remaining budget of ctx
// but at least [cleanupTimeout], and a failure is logged on the bare logger
// and returned.
func (application *Application) shutdownTelemetry(ctx context.Context) error {
	if !application.telemetryConfigured {
		return nil
	}

	budget := cleanupTimeout

	if deadline, ok := ctx.Deadline(); ok {
		budget = max(budget, time.Until(deadline))
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), budget)
	defer cancel()

	err := lifecycle.Protect(func() error {
		return application.telemetry.Stop(ctx)
	})

	if err != nil {
		application.bareLogger.ErrorContext(ctx, "telemetry shutdown failed", "err", err)
	}

	return err
}

// Start composes dependencies synchronously in order, starts telemetry, then
// executes Startup callbacks in order and launches runners and health checks.
// All composers finish before any Startup callback runs. On failure or context
// cancellation every registered Cleanup runs once in reverse order with a
// bounded uncanceled context, followed by telemetry finalization.
// Failures are logged by the application before telemetry finalization; errors
// before telemetry starts reach the configured log handler only.
// Starting is dispatched after composition and telemetry startup, before user
// Startup callbacks, so its listeners can log through active telemetry.
//
// ctx supplies startup cancellation only; synchronous composition and startup
// callbacks must cooperate with it. Runners use a context that keeps ctx's values
// but is canceled solely by Shutdown or a runner failure. Composition
// programmer panics trigger best-effort rollback and are re-panicked; Startup,
// runner, and Cleanup panics retain the lifecycle panic-to-error behavior.
// Do not call Shutdown synchronously from composition or Startup.
//
//	err := app.Start(ctx, func(composer *application.Composer) {
//		composer.Startup(connect)
//		composer.Cleanup(disconnect)
//	})
//	if err != nil {
//		return err
//	}
func (application *Application) Start(ctx context.Context, compose ...ComposerFunc) error {
	return application.execution.Start(ctx, application.composers(compose)...)
}

// Wait blocks until the runner group finishes or ctx ends, then returns the
// first runner failure, if any. Without runners it blocks until ctx ends or
// Shutdown begins. Caller cancellation alone is a normal wait completion and
// does not return ctx.Err or stop the application. Call Shutdown afterwards,
// or use Run to combine startup, waiting, and shutdown.
//
//	if err := app.Wait(ctx); err != nil {
//		return errors.Join(err, app.Shutdown(context.WithoutCancel(ctx)))
//	}
//	return app.Shutdown(context.WithoutCancel(ctx))
func (application *Application) Wait(ctx context.Context) error {
	return application.execution.Wait(ctx)
}

// Run starts the application, waits for runners or ctx, then shuts down with
// the configured shutdown timeout. Composition has the same ordering, failure,
// and panic semantics as [Application.Start].
// Lifecycle failures are already logged when Run returns. Telemetry has been
// finalized, so callers should use the result for exit status or recovery rather
// than logging it again. Telemetry finalization failures reach the log handler
// directly because export is no longer available.
//
//	if err := app.Run(ctx, func(composer *application.Composer) {
//		composer.Run(serve)
//	}); err != nil {
//		return err
//	}
func (application *Application) Run(ctx context.Context, compose ...ComposerFunc) error {
	return application.execution.Run(ctx, application.composers(compose)...)
}

// composers adapts callbacks while retaining one public composer per execution.
func (application *Application) composers(compose []ComposerFunc) []lifecycle.ScopeFunc {
	return scopeFuncs(&Composer{application: application}, compose)
}

// scopeFuncs binds each callback to composer, pointing it at the execution
// scope the callback runs in. The method forms and the root forms [Run] and
// [Start] share it, so one composer, with one provider cache, serves every
// callback of an execution.
func scopeFuncs(composer *Composer, compose []ComposerFunc) []lifecycle.ScopeFunc {
	callbacks := make([]lifecycle.ScopeFunc, len(compose))

	for index, callback := range compose {
		callbacks[index] = func(scope *lifecycle.Scope) {
			composer.scope = scope
			callback(composer)
		}
	}

	return callbacks
}

// rootScopes returns the runtime, composer and ordered callbacks that build the
// application from app and then run compose on the same composer. The first
// callback uses app like any provider, so values its settings take from other
// providers are cached for the later callbacks, then hands the built
// application's hooks to the runtime that already owns the cleanups the build
// registered. It panics with [ErrNilFunc] for a nil app.
func rootScopes(app *Provider[*Application], compose []ComposerFunc) (*lifecycle.Runtime, *Composer, []lifecycle.ScopeFunc) {
	if app == nil {
		panic(fmt.Errorf("app: root application provider: %w", ErrNilFunc))
	}

	runtime := lifecycle.NewPending()
	composer := &Composer{}

	build := func(scope *lifecycle.Scope) {
		composer.scope = scope
		built := composer.Use(app)

		if built == nil {
			composer.Require(fmt.Errorf("app: root application provider returned nil: %w", ErrNilApplication))
		}

		composer.Require(runtime.Adopt(built.execution))
		built.execution = runtime
		composer.application = built
	}

	return runtime, composer, append([]lifecycle.ScopeFunc{build}, scopeFuncs(composer, compose)...)
}

// Start builds the application from the root provider app, composes it with
// compose, and starts it like [Application.Start], returning the started
// application so the caller can Wait for it and Shutdown. One composer, with
// one provider cache and one cleanup stack, serves the whole call: app is used
// first, so providers its settings depend on (a log handler, telemetry) are
// built as ordinary providers, registrations they make are owned by the
// returned application, and later Use calls in compose return the same values.
//
// While app is being built, [Composer.App] panics with [ErrProviderCycle]
// because there is no application yet. If building fails through Must or
// Require, registered cleanups run in reverse order, the error is returned
// and reported once on stderr, since the application logger does not exist.
// A nil provider result returns an error wrapping [ErrNilApplication]. After a
// successful build, errors, panics and cancellation behave as in
// [Application.Start]; the returned application is nil on any error.
//
// app must build a new [Application] on every call: one that already started
// returns an error wrapping [ErrInvalidPhase]. A nil app panics with
// [ErrNilFunc].
//
//	app, err := application.Start(ctx, server.App, server.Compose)
//	if err != nil {
//		return err
//	}
//	defer app.Shutdown(context.WithoutCancel(ctx))
//	return app.Wait(ctx)
func Start(ctx context.Context, app *Provider[*Application], compose ...ComposerFunc) (*Application, error) {
	runtime, composer, scopes := rootScopes(app, compose)

	if err := runtime.Start(ctx, scopes...); err != nil {
		return nil, err
	}

	return composer.application, nil
}

// Run builds the application from the root provider app, composes it with
// compose, starts it, waits for runners or ctx, then shuts down with the
// configured shutdown timeout. Building, composition and lifecycle semantics are
// those of [Start] and [Application.Run]: lifecycle failures are already logged
// when Run returns, so use the result for exit status rather than logging it
// again. A failure while building the application is reported once on stderr.
// A nil app panics with [ErrNilFunc].
//
//	// cmd/server/main.go
//	return application.Run(ctx, server.App, server.Compose)
//
//	// internal/bootstrap/server/app.go
//	var App = application.Provide(func(compose *application.Composer) *application.Application {
//		return application.New({
//			Name: "shop",
//			Telemetry: compose.Use(bootstrap.Telemetry),
//		})
//	})
func Run(ctx context.Context, app *Provider[*Application], compose ...ComposerFunc) error {
	runtime, _, scopes := rootScopes(app, compose)

	return runtime.Run(ctx, scopes...)
}

// Shutdown cancels the runners, waits for them until ctx ends, and then runs
// every cleanup callback exactly once in reverse order, even if waiting
// timed out. Cleanup receives an uncanceled context with the remaining budget
// of ctx but at least ten seconds. The application ends in [StateStopped] only
// after telemetry finalization. Concurrent and
// later calls return the result of that single pass. Shutdown after a failed
// Start returns nil because Start already cleaned up.
//
// When telemetry is configured it is shut down last, after the "app stopped"
// log and the [Stopped] event, with the remaining budget of ctx but at least
// ten seconds, on every exit path; its error is joined into the result.
// These budgets are context deadlines, not forced interruption: a callback
// that ignores cancellation can keep cleanup or finalization from returning.
//
// While starting, Shutdown cancels startup and waits for its owner to roll back;
// ctx bounds that wait. Shutdown must not be called synchronously from
// composition, Startup, a runner, or a Cleanup callback.
//
//	if err := app.Shutdown(ctx); err != nil {
//		return err
//	}
func (application *Application) Shutdown(ctx context.Context) error {
	return application.execution.Shutdown(ctx)
}

// lifecycleSignal maps private execution outcomes to the public typed topics.
func (application *Application) lifecycleSignal(ctx context.Context, phase string, err error) {
	switch phase {
	case "starting":
		application.events.Signal(ctx, Starting)
	case "started":
		application.events.Signal(ctx, Started)
	case "stopping":
		application.events.Signal(ctx, Stopping)
	case "stopped":
		application.events.Signal(ctx, Stopped)
	case "failed":
		application.events.Emit(ctx, Failed, FailedEvent{Err: err})
	}
}
