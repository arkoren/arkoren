package application_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"arkoren.dev/core/application"
)

// TestStartRunsHooksInOrder checks the registration order of startup hooks.
// Both hooks must complete before Start reports success.
func TestStartRunsHooksInOrder(t *testing.T) {
	var order []int
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Startup(func(context.Context) error {
			order = append(order, 1)

			return nil
		})
		scope.Startup(func(context.Context) error {
			order = append(order, 2)

			return nil
		})
	}

	mustNil(t, app.Start(context.Background(), compose))
	t.Cleanup(func() {
		_ = app.Shutdown(context.Background())
	})

	if len(order) != 2 || order[0] != 1 || order[1] != 2 {
		t.Fatalf("order = %v, want [1 2]", order)
	}
}

// TestStartTwice checks that a running application rejects another start.
// Rejection must preserve the invalid-phase sentinel for callers.
func TestStartTwice(t *testing.T) {
	app := application.New()

	mustNil(t, app.Start(context.Background()))
	t.Cleanup(func() {
		_ = app.Shutdown(context.Background())
	})

	if err := app.Start(context.Background()); !errors.Is(err, application.ErrInvalidPhase) {
		t.Fatalf("error = %v, want ErrInvalidPhase", err)
	}
}

// TestStartCanceledBeforeFirstHook checks cancellation before startup work.
// No hook may run, and the application must enter its failed state.
func TestStartCanceledBeforeFirstHook(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Startup(func(context.Context) error {
			called = true

			return nil
		})
	}

	if err := app.Start(ctx, compose); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}

	if called {
		t.Fatal("hook ran after cancellation")
	}

	if app.State() != application.StateFailed {
		t.Fatalf("state = %v, want StateFailed", app.State())
	}
}

// TestStartFailureRunsAllCleanup checks that cleanup is active as soon as
// composition registers it, independently of which startup hooks completed.
func TestStartFailureRunsAllCleanup(t *testing.T) {
	var order []int
	stop := func(value int) func(context.Context) error {
		return func(context.Context) error {
			order = append(order, value)

			return nil
		}
	}

	failure := errors.New("startup failed")
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Startup(func(context.Context) error {
			return nil
		})
		scope.Cleanup(stop(1))
		scope.Startup(func(context.Context) error {
			return nil
		})
		scope.Cleanup(stop(2))
		scope.Startup(func(context.Context) error {
			return failure
		})
		scope.Cleanup(stop(3))
	}

	if err := app.Start(context.Background(), compose); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want %v", err, failure)
	}

	if !slices.Equal(order, []int{3, 2, 1}) {
		t.Fatalf("cleanup order = %v, want [3 2 1]", order)
	}

	if app.State() != application.StateFailed {
		t.Fatalf("state = %v, want StateFailed", app.State())
	}
}

// TestStartFailureRunsStopRegisteredByFailingHook checks cleanup registered
// during startup itself, including cleanup added by the hook that fails.
func TestStartFailureRunsStopRegisteredByFailingHook(t *testing.T) {
	cleaned := false
	failure := errors.New("startup failed")
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Startup(func(context.Context) error {
			scope.Cleanup(func(context.Context) error {
				cleaned = true

				return nil
			})

			return failure
		})
	}

	if err := app.Start(context.Background(), compose); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want %v", err, failure)
	}

	if !cleaned {
		t.Fatal("stop registered by failing hook did not run")
	}
}

// TestStartFailureDoesNotLaunchRunners checks that workers wait for all
// startup hooks; a hook failure must leave their launch channel untouched.
func TestStartFailureDoesNotLaunchRunners(t *testing.T) {
	started := make(chan struct{}, 1)
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Run(func(context.Context) error {
			started <- struct{}{}

			return nil
		})
		scope.Startup(func(context.Context) error {
			return errors.New("boom")
		})
	}

	if err := app.Start(context.Background(), compose); err == nil {
		t.Fatal("expected error")
	}

	select {
	case <-started:
		t.Fatal("runner launched after failed start")
	case <-time.After(20 * time.Millisecond):
	}
}

// TestStartRecoversPanic checks that a startup-hook panic becomes an error.
// Recovery must also leave the application in the failed state.
func TestStartRecoversPanic(t *testing.T) {
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Startup(func(context.Context) error {
			panic("boom")
		})
	}

	if err := app.Start(context.Background(), compose); err == nil {
		t.Fatal("expected panic error")
	}

	if app.State() != application.StateFailed {
		t.Fatalf("state = %v, want StateFailed", app.State())
	}
}

// TestStartupMayRegisterCleanup checks resources acquired during startup.
// Other registrations are sealed before the first startup hook executes.
func TestStartupMayRegisterCleanup(t *testing.T) {
	stopped := false
	app := application.New()

	mustNil(t, app.Start(context.Background(), func(scope *application.Composer) {
		scope.Startup(func(context.Context) error {
			noop := func(context.Context) error { return nil }

			mustPanic(t, application.ErrInvalidPhase, func() { scope.Startup(noop) })
			mustPanic(t, application.ErrInvalidPhase, func() { scope.Run(noop) })
			mustPanic(t, application.ErrInvalidPhase, func() { scope.Check("late", noop) })
			scope.Cleanup(func(context.Context) error {
				stopped = true

				return nil
			})

			return nil
		})
	}))
	mustNil(t, app.Shutdown(context.Background()))

	if !stopped {
		t.Fatal("startup cleanup did not run")
	}
}

// TestRunnerFailureFailsApplication checks propagation of the first worker
// failure through Wait, cancellation of its sibling, and loss of liveness.
func TestRunnerFailureFailsApplication(t *testing.T) {
	failure := errors.New("runner failed")
	canceled := make(chan struct{})
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Run(func(context.Context) error {
			return failure
		})
		scope.Run(func(ctx context.Context) error {
			<-ctx.Done()
			close(canceled)

			return nil
		})
	}

	mustNil(t, app.Start(context.Background(), compose))
	t.Cleanup(func() {
		_ = app.Shutdown(context.Background())
	})

	if err := app.Wait(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want %v", err, failure)
	}

	<-canceled

	if app.Live() {
		t.Fatal("application live after runner failure")
	}
}

// TestRunnerPanicFailsApplication checks recovery at the worker boundary.
// Wait must return an error instead of allowing a goroutine panic to escape.
func TestRunnerPanicFailsApplication(t *testing.T) {
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Run(func(context.Context) error {
			panic("boom")
		})
	}

	mustNil(t, app.Start(context.Background(), compose))
	t.Cleanup(func() {
		_ = app.Shutdown(context.Background())
	})

	if err := app.Wait(context.Background()); err == nil {
		t.Fatal("expected panic error")
	}
}

// TestRunnersUseContextDetachedFromStart checks that canceling the startup
// caller does not cancel workers after startup has completed.
func TestRunnersUseContextDetachedFromStart(t *testing.T) {
	startCtx, cancel := context.WithCancel(context.Background())
	seen := make(chan error, 1)
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Run(func(ctx context.Context) error {
			time.Sleep(20 * time.Millisecond)
			seen <- ctx.Err()
			<-ctx.Done()

			return nil
		})
	}

	mustNil(t, app.Start(startCtx, compose))
	cancel()
	t.Cleanup(func() {
		_ = app.Shutdown(context.Background())
	})

	if err := <-seen; err != nil {
		t.Fatalf("runner ctx error = %v, want nil", err)
	}
}

// TestShutdownRunsStopsInReverseOnce checks reverse stop registration order.
// Repeated shutdown must not repeat effects and must retain the stopped state.
func TestShutdownRunsStopsInReverseOnce(t *testing.T) {
	var mu sync.Mutex
	var order []int
	stop := func(value int) func(context.Context) error {
		return func(context.Context) error {
			mu.Lock()
			defer mu.Unlock()
			order = append(order, value)

			return nil
		}
	}

	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Cleanup(stop(1))
		scope.Cleanup(stop(2))
	}

	mustNil(t, app.Start(context.Background(), compose))

	mustNil(t, app.Shutdown(context.Background()))
	mustNil(t, app.Shutdown(context.Background()))

	if len(order) != 2 || order[0] != 2 || order[1] != 1 {
		t.Fatalf("order = %v, want [2 1]", order)
	}

	if app.State() != application.StateStopped {
		t.Fatalf("state = %v, want StateStopped", app.State())
	}
}

// TestShutdownReturnsStopErrors checks that stop errors remain discoverable.
// A second shutdown must return the same recorded failure.
func TestShutdownReturnsStopErrors(t *testing.T) {
	failure := errors.New("stop failed")
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Cleanup(func(context.Context) error {
			return failure
		})
	}

	mustNil(t, app.Start(context.Background(), compose))

	if err := app.Shutdown(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want %v", err, failure)
	}

	if err := app.Shutdown(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("second error = %v, want %v", err, failure)
	}
}

// TestShutdownTimeoutStillRunsStops checks cleanup after worker waiting times
// out; the deadline error must not prevent registered stops from running.
func TestShutdownTimeoutStillRunsStops(t *testing.T) {
	stopped := false
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Run(func(context.Context) error {
			select {}
		})
		scope.Cleanup(func(context.Context) error {
			stopped = true

			return nil
		})
	}

	mustNil(t, app.Start(context.Background(), compose))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	t.Cleanup(cancel)

	if err := app.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want DeadlineExceeded", err)
	}

	if !stopped {
		t.Fatal("stop did not run after timeout")
	}
}

// TestShutdownBeforeStart checks the initial lifecycle boundary.
// A never-started application must return the invalid-phase sentinel.
func TestShutdownBeforeStart(t *testing.T) {
	app := application.New()

	if err := app.Shutdown(context.Background()); !errors.Is(err, application.ErrInvalidPhase) {
		t.Fatalf("error = %v, want ErrInvalidPhase", err)
	}
}

// TestShutdownAfterFailedStart checks shutdown after startup rollback.
// The completed cleanup must permit shutdown without a second failure.
func TestShutdownAfterFailedStart(t *testing.T) {
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Startup(func(context.Context) error {
			return errors.New("boom")
		})
	}

	_ = app.Start(context.Background(), compose)

	mustNil(t, app.Shutdown(context.Background()))
}

// TestShutdownAbortsStart checks cancellation of an in-flight startup hook.
// Shutdown must finish while Start returns the cancellation error.
func TestShutdownAbortsStart(t *testing.T) {
	entered := make(chan struct{})
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Startup(func(ctx context.Context) error {
			close(entered)
			<-ctx.Done()

			return ctx.Err()
		})
	}

	done := make(chan error, 1)

	go func() {
		done <- app.Start(context.Background(), compose)
	}()

	<-entered

	mustNil(t, app.Shutdown(context.Background()))

	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("start error = %v, want context.Canceled", err)
	}
}

// TestWaitBeforeStart checks that waiting requires an active lifecycle.
// It must reject the new state rather than block indefinitely.
func TestWaitBeforeStart(t *testing.T) {
	app := application.New()

	if err := app.Wait(context.Background()); !errors.Is(err, application.ErrInvalidPhase) {
		t.Fatalf("error = %v, want ErrInvalidPhase", err)
	}
}

// TestRunStopsOnContextCancel checks the combined lifecycle convenience call.
// Caller cancellation must invoke stops and leave a stopped application.
func TestRunStopsOnContextCancel(t *testing.T) {
	stopped := false
	app := application.New({
		ShutdownTimeout: time.Second,
	})

	compose := func(scope *application.Composer) {
		scope.Cleanup(func(context.Context) error {
			stopped = true

			return nil
		})
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)

	mustNil(t, app.Run(ctx, compose))

	if !stopped || app.State() != application.StateStopped {
		t.Fatalf("stopped = %v, state = %v", stopped, app.State())
	}
}

// TestRunReturnsRunnerFailure checks that Run preserves the worker error.
// Automatic shutdown must not replace the original cause with cancellation.
func TestRunReturnsRunnerFailure(t *testing.T) {
	failure := errors.New("runner failed")
	app := application.New()
	compose := func(scope *application.Composer) {
		scope.Run(func(context.Context) error {
			return failure
		})
	}

	if err := app.Run(context.Background(), compose); !errors.Is(err, failure) {
		t.Fatalf("error = %v, want %v", err, failure)
	}
}

// runWithin runs app until it returns or the fake clock advances by limit,
// reporting whether Run returned and its result. It must be called inside a
// synctest bubble.
func runWithin(ctx context.Context, app *application.Application, limit time.Duration, compose func(*application.Composer)) (bool, error) {
	result := make(chan error, 1)

	go func() {
		result <- app.Run(ctx, compose)
	}()

	select {
	case err := <-result:
		return true, err
	case <-time.After(limit):
		return false, nil
	}
}

// TestRunExitsWhenLastRunnerReturnsWithCheck ensures a registered check does
// not keep a one-shot process alive after its only runner returns nil.
func TestRunExitsWhenLastRunnerReturnsWithCheck(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		app := application.New()

		returned, err := runWithin(t.Context(), app, time.Minute, func(compose *application.Composer) {
			compose.Check("database", func(context.Context) error {
				return nil
			})
			compose.Run(func(context.Context) error {
				return nil
			})
		})

		if !returned || err != nil {
			t.Fatalf("Run returned = %v, err = %v; want a clean exit", returned, err)
		}
	})
}

// TestRunExitsWhenCheckFailsFirstThenPasses ensures a failing check pass does
// not prevent exit and that the monitor goroutine is gone afterwards:
// synctest fails the test when a goroutine in the bubble outlives it.
func TestRunExitsWhenCheckFailsFirstThenPasses(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		app := application.New({
			ReadinessInterval: time.Second,
		})

		var calls atomic.Int64

		returned, err := runWithin(t.Context(), app, time.Minute, func(compose *application.Composer) {
			compose.Check("database", func(context.Context) error {
				if calls.Add(1) == 1 {
					return errors.New("not ready")
				}

				return nil
			})
			compose.Run(func(ctx context.Context) error {
				time.Sleep(3 * time.Second)

				return nil
			})
		})

		if !returned || err != nil {
			t.Fatalf("Run returned = %v, err = %v; want a clean exit", returned, err)
		}

		if calls.Load() < 2 {
			t.Fatalf("check ran %d times, want a failing then a passing pass", calls.Load())
		}
	})
}

// TestRunWithChecksAndNoRunnersBlocksUntilCancel keeps a process that only
// registers checks alive until its context ends.
func TestRunWithChecksAndNoRunnersBlocksUntilCancel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		app := application.New()
		ctx, cancel := context.WithCancel(t.Context())

		result := make(chan error, 1)

		go func() {
			result <- app.Run(ctx, func(compose *application.Composer) {
				compose.Check("database", func(context.Context) error {
					return nil
				})
			})
		}()

		time.Sleep(time.Hour)
		synctest.Wait()

		select {
		case err := <-result:
			t.Fatalf("Run returned early: %v", err)
		default:
		}

		cancel()

		if err := <-result; err != nil {
			t.Fatal(err)
		}
	})
}

// TestRunRunnerErrorStillCancelsWithCheck keeps the failure path: a runner
// error ends the process with that error even when checks are registered.
func TestRunRunnerErrorStillCancelsWithCheck(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		app := application.New()
		boom := errors.New("boom")

		returned, err := runWithin(t.Context(), app, time.Minute, func(compose *application.Composer) {
			compose.Check("database", func(context.Context) error {
				return nil
			})
			compose.Run(func(context.Context) error {
				return boom
			})
		})

		if !returned || !errors.Is(err, boom) {
			t.Fatalf("Run returned = %v, err = %v; want %v", returned, err, boom)
		}
	})
}
