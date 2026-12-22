package workflow

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"arkoren.dev/core/internal/name"
	"arkoren.dev/core/options"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/workflow/internal/execution"
)

// defaultStepSpec is the policy of a step that sets nothing: run once, with a
// one minute timeout and, should retries be enabled, a backoff that starts at
// one second, doubles, and stops growing at 30 seconds. [NewStep] resolves its
// literals over it and [Step.Derive] over the stored policy.
var defaultStepSpec = StepSpec{
	Attempts: 1,
	Initial:  time.Second,
	Factor:   2,
	Max:      30 * time.Second,
	Timeout:  time.Minute,
}

// Step is a named, typed unit of side-effecting work that a workflow runs
// through [Context.Step]. A driver may retry and record it. Create it with
// [NewStep] and configure it with [StepOptions] literals.
//
// A Step is an immutable definition: [Step.Derive] returns a modified copy that
// keeps the name, and the first error found is kept and reported by
// [Step.Err]. [Handlers] and [Context.Step] reject a step whose Err is not
// nil. To change the settings of one call, derive a step and pass that
// instead. Always create steps with [NewStep]; the zero value has no name and
// no function.
//
// Example:
//
//	var Charge = workflow.NewStep("charge-card", charge, {
//		Attempts: 5,
//		Backoff: {
//			Initial: time.Second,
//			Factor:  2,
//			Max:     time.Minute,
//		},
//		Timeout: 30 * time.Second,
//	})
//
//	// Inside a workflow, for this call only:
//	singleAttempt := Charge.Derive({
//		Attempts: 1,
//	})
//	receipt, err := workflowContext.Step(singleAttempt, order)
type Step[In, Out any] struct {
	// name is the stable identifier of the step.
	name string

	// fn is the step body.
	fn func(context.Context, In) (Out, error)

	// spec is the completed policy of the step.
	spec StepSpec

	// err is the first error found while building the step.
	err error
}

// StepOptions configures [NewStep] and [Step.Derive]. Every field is optional;
// zero selects the default (for [Step.Derive], the value the step already
// has), and where an explicit zero means something the setting says which
// value to use instead. A later literal replaces the non-zero fields of an
// earlier one (see [options.Merge]); a [Backoff] group replaces the earlier
// group whole.
//
// Example:
//
//	var Charge = workflow.NewStep("charge", charge, {
//		Attempts: 3,
//		Timeout:  30 * time.Second,
//	})
type StepOptions struct {
	// Attempts is the maximum number of executions. Zero, the default, is one:
	// no retry. A negative value also counts as one.
	Attempts int

	// Backoff is the delay policy between attempts. It is used only when
	// Attempts allows retries. A group left empty keeps the default.
	Backoff Backoff

	// Timeout bounds one execution. Zero, the default, is one minute;
	// -1 means no limit. Any other negative value makes [Step.Err]
	// report [ErrInvalidOptions].
	Timeout time.Duration
}

// Backoff is the retry delay policy of a step (see [StepOptions.Backoff]).
// In [NewStep] a zero field takes its default; in [Step.Derive] it keeps the
// value of the step being derived. A negative value other than -1
// makes [Step.Err] report [ErrInvalidOptions].
//
// Example:
//
//	var policy = workflow.StepOptions{
//		Attempts: 3,
//		Backoff: {
//			Initial: 2 * time.Second,
//			Max:     -1,
//		},
//	}
type Backoff struct {
	// Initial is the delay before the first retry. Zero, the default, is one
	// second. -1 requests no deliberate positive delay, not an engine
	// default: engines unable to express it with multiple attempts return
	// [ErrUnsupported] before scheduling or executing that call; the
	// declaration itself remains valid.
	Initial time.Duration

	// Factor multiplies the delay after each retry. Zero, the default, is two.
	// A value below one, NaN and infinities count as one (a constant delay), so
	// the published policy stays usable by native engines and the memory
	// driver.
	Factor float64

	// Max caps the delay between retries. Zero, the default, is 30 seconds;
	// -1 means no cap.
	Max time.Duration
}

// NewStep returns the step called identity that runs fn. The name must satisfy
// the shared identifier rule of 1-64 lowercase letters, digits, or hyphens
// with no hyphen at either end, and fn must not be nil. Violations are kept
// on the value and reported by [Step.Err], [Handlers], and [Context.Step] as
// [ErrInvalidName] or [ErrNilFunc]. Steps run once by default with a one
// minute timeout. Return [Permanent] from fn to stop retries.
// The default retry backoff starts at one second, multiplies by two, and caps
// at 30 seconds; it is used only when the configured attempts allow retries.
//
// The optional layers are merged in order, later non-zero fields winning. The
// first invalid input, in the order name, fn, backoff, timeout, is kept on the
// value; nothing panics. fn and its captures stay shared.
//
// Example:
//
//	charge := workflow.NewStep("charge", chargeCard, {
//		Attempts: 3,
//	})
//	registry, err := workflow.Handlers(charge)
//	if err != nil {
//		return err
//	}
//	_ = registry
func NewStep[In, Out any](identity string, fn func(context.Context, In) (Out, error), layers ...StepOptions) *Step[In, Out] {
	step := &Step[In, Out]{
		name: identity,
		fn:   fn,
	}

	nameErr := name.Identifier(identity)

	switch {
	case nameErr != nil:
		step.err = fmt.Errorf("step name %q: %w: %w", identity, ErrInvalidName, nameErr)
	case fn == nil:
		step.err = fmt.Errorf("step %s: %w", identity, ErrNilFunc)
	}

	step.spec, step.err = resolveStep(identity, defaultStepSpec, step.err, options.Merge(layers))

	return step
}

// Derive returns a detached step with the same name, function, policy, and
// first error, followed by the supplied edits. The layers are merged in order
// and each non-zero field replaces the stored value, including the fields of a
// [Backoff] group, so a literal that sets only Attempts keeps the stored
// backoff and timeout. Defaults are not reapplied and the base is never
// mutated. Use the result for one [Context.Step] call. An invalid base keeps
// its error whatever the layers say.
//
// Example:
//
//	singleAttempt := charge.Derive({
//		Attempts: 1,
//	})
//	receipt, err := workflowContext.Step(singleAttempt, order)
func (step *Step[In, Out]) Derive(layers ...StepOptions) *Step[In, Out] {
	derived := *step
	derived.spec, derived.err = resolveStep(step.name, step.spec, step.Err(), options.Merge(layers))

	return &derived
}

// resolveStep completes settings over base and returns the resulting policy
// with the first error. base supplies every zero field: the defaults for a new
// step, the stored policy for a derived one. An error already found (first)
// wins and leaves the base policy untouched. -1 becomes the zero
// value the engines read as "no delay", "no cap" or "no limit".
func resolveStep(identity string, base StepSpec, first error, settings StepOptions) (StepSpec, error) {
	if first != nil {
		return base, first
	}

	spec := base

	if settings.Attempts != 0 {
		spec.Attempts = max(settings.Attempts, 1)
	}

	backoff := settings.Backoff

	if backoff.Initial < -1 || backoff.Max < -1 {
		return base, fmt.Errorf("step %s: negative backoff: %w", identity, ErrInvalidOptions)
	}

	if settings.Timeout < -1 {
		return base, fmt.Errorf("step %s: negative timeout %s: %w", identity, settings.Timeout, ErrInvalidOptions)
	}

	spec.Initial = settingOr(backoff.Initial, spec.Initial)
	spec.Max = settingOr(backoff.Max, spec.Max)
	spec.Timeout = settingOr(settings.Timeout, spec.Timeout)

	if backoff.Factor != 0 {
		spec.Factor = max(backoffFactor(backoff.Factor), 1)
	}

	return spec, nil
}

// settingOr returns current when setting is zero, zero when it is -1,
// and setting otherwise.
func settingOr(setting, current time.Duration) time.Duration {
	switch setting {
	case 0:
		return current
	case -1:
		return 0
	default:
		return setting
	}
}

// Name returns the stable identifier supplied to [NewStep]. Deriving a policy
// preserves this name so the same registered handler serves the derived step.
//
// Example:
//
//	name := workflow.NewStep("charge", charge).Name()
//	fmt.Println(name) // charge
func (step *Step[In, Out]) Name() string {
	return step.name
}

// Err returns the first declaration error, or nil for a valid step. Derive
// retains this error; later settings cannot repair an invalid declaration.
// The zero Step reports ErrInvalidName because it has no declaration identity.
//
// Example:
//
//	step := workflow.NewStep("Bad", charge)
//	if errors.Is(step.Err(), workflow.ErrInvalidName) {
//		return step.Err()
//	}
func (step *Step[In, Out]) Err() error {
	if step.err == nil && step.name == "" {
		return fmt.Errorf("step was not built with NewStep: %w", ErrInvalidName)
	}

	return step.err
}

// definition seals the set of registry declarations to workflows and steps.
func (step *Step[In, Out]) definition() {
}

// register validates and snapshots the name, policy, and typed function into
// registry. The handler never reads through the published step pointer after
// registration; later assignment through that pointer cannot change execution.
func (step *Step[In, Out]) register(registry *Registry) error {
	if step == nil {
		return fmt.Errorf("register step: %w", ErrNilFunc)
	}

	if err := step.Err(); err != nil {
		return fmt.Errorf("register step: %w", err)
	}

	if registry.taken(step.name) {
		return fmt.Errorf("register step %s: %w", step.name, ErrDuplicateName)
	}

	codec := registry.codec
	identity, fn := step.name, step.fn
	service := registry.telemetry

	registry.steps[identity] = StepHandler{
		Name: identity,
		Spec: step.spec,
		Handle: func(ctx context.Context, raw []byte) (out []byte, err error) {
			ctx, observation := beginObservation(ctx, service, "step_attempt", telemetry.Internal)
			defer func() {
				endObservation(ctx, observation, err)
			}()
			defer execution.Protect(ctx, slog.Default().With(slog.String("step", identity)), nil, Permanent, &err)

			var input In

			if err := DecodeValue(codec, raw, &input); err != nil {
				return nil, Permanent(fmt.Errorf("step %s: %w", identity, err))
			}

			result, err := fn(ctx, input)

			if err != nil {
				return nil, err
			}

			return EncodeValue(codec, result)
		},
	}

	return nil
}
