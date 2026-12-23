package workflow

import (
	"context"
	"fmt"
	"time"

	"arkoren.dev/core/internal/name"
	"arkoren.dev/core/options"
	"arkoren.dev/core/service/workflow/internal/execution"
)

// Definition is a workflow or step that a [Driver] can run. [*Workflow] and
// [*Step] implement it; pass them to [Handlers].
// The interface is sealed so registry validation and typed decoding remain
// owned by this package rather than arbitrary caller implementations.
//
//	definitions := []workflow.Definition{Onboard, SendWelcome}
//	registry, err := workflow.NewRegistry({
//		Definitions: definitions,
//	})
//	if err != nil {
//		return err
//	}
//	_ = registry.Workflows()
type Definition interface {
	// definition limits implementations to workflow-owned declarations.
	definition()
	// register installs the declaration's handler in registry.
	register(registry *Registry) error
}

// Workflow is a named, typed, durable function together with the run settings
// that are application code rather than transport data. Create it with [New],
// configure it with [Options] literals, pass it to [Handlers] on the worker,
// and start it with [Client.Start].
//
// A Workflow is an immutable published definition: the first error found is
// kept and reported by [Workflow.Err]. [Handlers] rejects a workflow whose Err
// is not nil. Always create workflows with [New]; the zero value has no name
// and no function.
//
// Example:
//
//	var Onboard = workflow.New("onboard", onboard, {
//		MaxDuration: 24 * time.Hour,
//		Retention:   7 * 24 * time.Hour,
//		Description: "Welcomes a new user and waits for confirmation.",
//	})
type Workflow[In, Out any] struct {
	// name is the stable identifier of the workflow.
	name string

	// fn is the workflow body.
	fn func(*Context, In) (Out, error)

	// spec is the completed run settings.
	spec WorkflowSpec

	// err is the first error found while building the workflow.
	err error
}

// Options configures [New]. Every field is optional except MaxDuration, which
// has no default and must be set before the workflow is registered. A later
// literal replaces the non-zero fields of an earlier one (see
// [options.Merge]), so a shared policy can be refined per workflow.
//
// Example:
//
//	var Onboard = workflow.New("onboard", onboard, {
//		MaxDuration: 24 * time.Hour,
//		Description: "Welcomes a new user.",
//	})
type Options struct {
	// MaxDuration bounds the whole run. When it expires the run fails with
	// [ErrTimeout]. It has no default: [Handlers] and [NewRegistry] fail with
	// [ErrMissingMaxDuration] for a workflow that leaves it zero, while
	// [Workflow.Err] does not check it. A negative value makes [Workflow.Err]
	// report [ErrInvalidOptions].
	MaxDuration time.Duration

	// Retention is how long the engine keeps a finished run. Zero, the default,
	// uses the engine default. A negative value makes [Workflow.Err] report
	// [ErrInvalidOptions].
	Retention time.Duration

	// Description is free text that documents the workflow. The default is
	// empty.
	Description string
}

// New returns the workflow called identity that runs fn. The name must satisfy
// the shared identifier rule of 1-64 lowercase letters, digits, or hyphens
// with no hyphen at either end, and fn must not be nil. Violations are kept
// on the value and reported by [Workflow.Err] and [Handlers] as
// [ErrInvalidName] or [ErrNilFunc]. fn must use the
// [Context] for time, randomness, and side effects, so a driver can replay it.
// Set [Options.MaxDuration] before registering: it is required.
//
// The optional layers are merged in order, later non-zero fields winning. The
// first invalid input, in the order name, fn, retention, max duration, is kept
// on the value; nothing panics. fn and its captures stay shared.
//
// Example:
//
//	onboard := workflow.New("onboard", onboardUser, {
//		MaxDuration: 24 * time.Hour,
//	})
//	registry, err := workflow.Handlers(onboard)
//	if err != nil {
//		return err
//	}
//	_ = registry
func New[In, Out any](identity string, fn func(*Context, In) (Out, error), layers ...Options) *Workflow[In, Out] {
	settings := options.Merge(layers)

	definition := &Workflow[In, Out]{
		name: identity,
		fn:   fn,
		spec: WorkflowSpec{
			MaxDuration: settings.MaxDuration,
			Retention:   settings.Retention,
			Description: settings.Description,
		},
	}

	nameErr := name.Identifier(identity)

	switch {
	case nameErr != nil:
		definition.err = fmt.Errorf("workflow name %q: %w: %w", identity, ErrInvalidName, nameErr)
	case fn == nil:
		definition.err = fmt.Errorf("workflow %s: %w", identity, ErrNilFunc)
	case settings.Retention < 0:
		definition.err = fmt.Errorf("workflow %s: negative retention %s: %w", identity, settings.Retention, ErrInvalidOptions)
	case settings.MaxDuration < 0:
		definition.err = fmt.Errorf("workflow %s: max duration %s: %w", identity, settings.MaxDuration, ErrInvalidOptions)
	}

	return definition
}

// Name returns the stable identifier supplied to [New]. Settings cannot change
// it; registration and client operations use this name across processes.
//
// Example:
//
//	name := workflow.New("onboard", onboard).Name()
//	fmt.Println(name) // onboard
func (workflow *Workflow[In, Out]) Name() string {
	return workflow.name
}

// Err returns the first declaration error, or nil for valid construction.
// Missing MaxDuration is checked only by [Handlers], not by Err.
// A zero Workflow reports ErrInvalidName before registration-only checks.
//
// Example:
//
//	definition := workflow.New("Bad", onboard)
//	if errors.Is(definition.Err(), workflow.ErrInvalidName) {
//		return definition.Err()
//	}
func (workflow *Workflow[In, Out]) Err() error {
	if workflow.err == nil && workflow.name == "" {
		return fmt.Errorf("workflow was not built with New: %w", ErrInvalidName)
	}

	return workflow.err
}

// definition seals the set of registry declarations to workflows and steps.
func (workflow *Workflow[In, Out]) definition() {
}

// register validates and snapshots the name, policy, and typed function into
// registry. The handler does not retain the published pointer, so assigning a
// different definition through that pointer cannot change registered execution.
func (workflow *Workflow[In, Out]) register(registry *Registry) error {
	if workflow == nil {
		return fmt.Errorf("register workflow: %w", ErrNilFunc)
	}

	if err := workflow.Err(); err != nil {
		return fmt.Errorf("register workflow: %w", err)
	}

	if workflow.spec.MaxDuration <= 0 {
		return fmt.Errorf("register workflow %s: %w", workflow.name, ErrMissingMaxDuration)
	}

	if registry.taken(workflow.name) {
		return fmt.Errorf("register workflow %s: %w", workflow.name, ErrDuplicateName)
	}

	codec := registry.codec
	identity, fn := workflow.name, workflow.fn

	registry.workflows[identity] = WorkflowHandler{
		Name: identity,
		Spec: workflow.spec,
		Handle: func(rt Runtime, raw []byte) (out []byte, err error) {
			// Runtime carries no context.Context, so the panic log cannot be correlated.
			defer execution.Protect(context.Background(), rt.Logger(), execution.Repanicker(rt), nil, &err)

			var input In

			if err := DecodeValue(codec, raw, &input); err != nil {
				return nil, Permanent(fmt.Errorf("workflow %s: %w", identity, err))
			}

			result, err := fn(newContext(rt, codec), input)

			if err != nil {
				return nil, err
			}

			return EncodeValue(codec, result)
		},
	}

	return nil
}
