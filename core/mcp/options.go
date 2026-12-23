package mcp

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"arkoren.dev/core/options"
	"arkoren.dev/foundation/validate"
)

// ToolOptions configures [NewTool]. Every field is optional. A later literal
// replaces the non-zero fields of an earlier one (see [options.Merge]), so one
// literal can hold shared policy and another the details of one tool. The type
// is not generic: the typed schemas are interface fields that [NewTool] checks
// against the handler's input and output types, and a mismatch is reported by
// [Tool.Err] naming the tool, the field and both types.
//
// Example:
//
//	var lookup = mcp.NewTool("orders.get", findOrder, {
//		Description: "One order with its current status.",
//		ReadOnly:    true,
//		ClosedWorld: true,
//	})
type ToolOptions struct {
	// Description explains the tool to a client. The default is empty.
	Description string

	// Input is the schema that parses the arguments, for example a
	// [validate.Struct] with field rules. It must be a validate.Schema of the
	// handler's input type, and describe a JSON object. The default is the
	// schema inferred from the Go input type. Parse runs once per permitted
	// call; rule violations wrap [ErrInvalidInput] and operational Check
	// failures wrap [ErrInputSchema], which must stay private.
	Input validate.Rule

	// Output is the schema published for the emitted object. It must be a
	// validate.Schema of the handler's output type and describe a JSON object.
	// The default is inferred from the Go output type. Only JSON-expressible
	// rules reach the adapter: normalizers and Check functions are not run on
	// output, and output is never parsed.
	Output validate.Rule

	// ReadOnly is the hint that the tool does not mutate its environment.
	// Hints are descriptive and never enforce authorization or execution
	// policy. The default is false.
	ReadOnly bool

	// NonDestructive withdraws the destructive-effects hint, which is sent by
	// default. It is relevant only when ReadOnly is false and never triggers
	// confirmation.
	NonDestructive bool

	// Idempotent is the hint that repeating a call with the same arguments has
	// no further effect. It causes no retries or deduplication. The default is
	// false.
	Idempotent bool

	// ClosedWorld withdraws the open-world hint, which is sent by default. It
	// describes a closed domain, not an enforced network restriction.
	ClosedWorld bool

	// Available is the request-time capability policy. It must be
	// observational and concurrency-safe, and may run for both listing and
	// calling with the same context. Use it for roles or plans, not for
	// argument-dependent resource authorization: handlers still authorize the
	// resources they access. Panics propagate in core and are recovered by
	// protocol adapters, like handler panics. Nil, the default, offers the tool
	// to everyone.
	Available func(context.Context) (bool, error)

	// CLI is the optional command presentation. Leave it zero for none. When
	// any member is set, Group and Operation must be identifiers, Role one of
	// the accepted values, and Positional distinct top-level input properties.
	// Examples are checked by strict typed decoding only, never against schema
	// rules or the handler. Custom JSON unmarshaling methods can run during
	// that check, so they must be safe at construction time. The slices are
	// copied when the tool is published.
	CLI CLIInfo
}

// NewTool publishes an immutable tool from a typed handler. In and Out are
// inferred from handler, and the optional layers are merged in order, later
// layers winning (see [ToolOptions]). It performs no protocol I/O and neither
// calls handler nor evaluates the availability policy. Names contain 1-128
// ASCII letters, digits, underscores, dots or hyphens. Both schemas must
// describe JSON objects; an omitted schema is inferred from the Go type.
//
// Invalid declarations never panic. The first problem, in the order name,
// handler, input schema, output schema, CLI presentation, is kept and reported
// by [Tool.Err] and by [Tool.Call]. A schema that does not validate the
// handler's type is such a problem, and its message names the tool, the field
// and both types. JSON methods used by schema export or CLI example decoding
// are application code and must be safe to run during construction.
//
// Example:
//
//	status := func(ctx context.Context, in mcp.NoInput) (struct{}, error) {
//		return struct{}{}, nil
//	}
//
//	tool := mcp.NewTool("status", status, {
//		Description: "Read status",
//		ReadOnly:    true,
//	})
//	if err := tool.Err(); err != nil {
//		panic(err)
//	}
func NewTool[In, Out any](
	name string,
	handler func(context.Context, In) (Out, error),
	layers ...ToolOptions,
) Tool {
	settings := options.Merge(layers)
	tool := Tool{
		info: ToolInfo{
			Name:        name,
			Description: settings.Description,
			Annotations: Annotations{
				ReadOnly:    settings.ReadOnly,
				Destructive: !settings.NonDestructive,
				Idempotent:  settings.Idempotent,
				OpenWorld:   !settings.ClosedWorld,
			},
		},
		available: settings.Available,
	}

	if !toolName.MatchString(name) {
		tool.err = errors.New("name must contain 1–128 ASCII letters, digits, _, . or -")
	}

	if handler == nil {
		tool.err = cmp.Or(tool.err, errors.New("handler is nil"))
	}

	input, data, err := objectSchema[In](name, "Input", settings.Input)
	tool.err = cmp.Or(tool.err, err)
	tool.info.InputSchema = data

	_, data, err = objectSchema[Out](name, "Output", settings.Output)
	tool.err = cmp.Or(tool.err, err)
	tool.info.OutputSchema = data

	if !reflect.ValueOf(settings.CLI).IsZero() {
		tool.info.CLI = cloneCLI(&settings.CLI)
		tool.err = cmp.Or(tool.err, validateCLI[In](tool.info))
	}

	tool.call = func(ctx context.Context, arguments jsontext.Value) (jsontext.Value, error) {
		value, err := decodeInput(ctx, arguments, input)

		if err != nil {
			return nil, err
		}

		if err := ctx.Err(); err != nil {
			return nil, err
		}

		output, err := handler(ctx, value)

		if err != nil {
			return nil, err
		}

		return encodeOutput(output)
	}

	return tool
}

// decodeInput performs strict typed decoding before exactly one schema Parse.
// JSON errors and rule violations wrap ErrInvalidInput. Other schema failures
// wrap ErrInputSchema so adapters cannot disclose an operational Check error.
// Every failure preserves its original cause for local errors.Is/As inspection.
func decodeInput[In any](ctx context.Context, arguments jsontext.Value, schema validate.Schema[In]) (In, error) {
	var value In

	if err := json.Unmarshal(arguments, &value, json.RejectUnknownMembers(true)); err != nil {
		return value, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	value, err := schema.Parse(ctx, value)

	if err != nil {
		// violations marks only caller-correctable rules, not Check infrastructure.
		var violations validate.Errors

		if !errors.As(err, &violations) {
			return value, fmt.Errorf("%w: %w", ErrInputSchema, err)
		}

		return value, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return value, nil
}

// objectSchema resolves one typed schema field of [ToolOptions]: a nil rule
// selects the schema inferred from T, anything else must be a validate.Schema[T].
// It snapshots the schema's JSON document without executing rules and requires
// an object root. The tool and field names only shape the error, which is also
// returned for a typed nil schema pointer. On error the schema and document are
// nil and the tool is already invalid, so the caller keeps only the error.
func objectSchema[T any](tool, field string, rule validate.Rule) (validate.Schema[T], jsontext.Value, error) {
	var schema validate.Schema[T]

	if rule == nil {
		schema = validate.Infer[T]()
	} else {
		var ok bool

		if schema, ok = rule.(validate.Schema[T]); !ok {
			return nil, nil, fmt.Errorf("tool %q: %s is %T, which does not validate %s", tool, field, rule, reflect.TypeFor[T]())
		}
	}

	label := strings.ToLower(field) + " schema"

	if value := reflect.ValueOf(schema); value.Kind() == reflect.Pointer && value.IsNil() {
		return nil, nil, fmt.Errorf("%s: schema is nil", label)
	}

	data, err := schema.JSONSchema()

	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", label, err)
	}

	var header struct {
		// Type limits declarations to JSON objects rather than unions.
		Type string `json:"type"`
	}

	if err := json.Unmarshal(data, &header); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", label, err)
	}

	if header.Type != "object" {
		return nil, nil, fmt.Errorf("%s: schema must describe a JSON object", label)
	}

	return schema, slices.Clone(data), nil
}
