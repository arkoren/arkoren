package mcp

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
)

// Example is a documented argument object, never an invocation. Input is copied
// when captured and reported; examples do not execute schema rules or handlers.
// Publication checks typed JSON decoding, which may invoke custom unmarshaling
// methods. Those application methods must be safe to run during construction.
//
// Example: sample := mcp.Example{Description: "Recent", Input: jsontext.Value(`{"limit":10}`)}
type Example struct {
	// Description explains the example's purpose, not its result.
	// Example: fmt.Println(sample.Description)
	Description string `json:"description"`
	// Input is a JSON argument object compatible with the tool's Go input type.
	// Example: fmt.Println(string(sample.Input))
	Input jsontext.Value `json:"input"`
}

// CLIInfo reports optional CLI presentation in tools/list metadata. It does not
// rename the protocol tool or grant permissions. Cursor indicates ordinary
// bounded calls with cursor arguments, not a separate streaming transport.
// Roles label diagnostic meaning for clients, not command aliases or policy.
// Field examples below inspect a published Tool; its CLI report can be nil.
//
// Example: if info := tool.Describe(); info.CLI != nil { fmt.Println(info.CLI.Operation) }
type CLIInfo struct {
	// Group is the CLI namespace; protocol names remain unchanged.
	//
	// Example:
	//
	//	if info := tool.Describe().CLI; info != nil {
	//		fmt.Println(info.Group)
	//	}
	Group string `json:"group"`
	// Operation is the command within Group.
	//
	// Example:
	//
	//	if info := tool.Describe().CLI; info != nil {
	//		fmt.Println(info.Operation)
	//	}
	Operation string `json:"operation"`
	// Summary optionally describes the group in help output.
	//
	// Example:
	//
	//	if info := tool.Describe().CLI; info != nil {
	//		fmt.Println(info.Summary)
	//	}
	Summary string `json:"summary,omitzero"`
	// Role optionally labels a diagnostic meaning, such as identity or health.
	// Empty means unspecified; a role neither authorizes use nor promises safety.
	//
	// Example:
	//
	//	if info := tool.Describe().CLI; info != nil {
	//		fmt.Println(info.Role)
	//	}
	Role string `json:"role,omitzero"`
	// Cursor advertises follow through repeated bounded tool calls. The handler
	// still owns cursor arguments and results; this field installs no behavior.
	//
	// Example:
	//
	//	if info := tool.Describe().CLI; info != nil {
	//		fmt.Println(info.Cursor)
	//	}
	Cursor bool `json:"cursor,omitzero"`
	// Positional lists input property names in command-line argument order. It
	// keeps omitempty, not omitzero: encoding/json/v2 then also drops an empty
	// non-nil slice, keeping the published metadata shape unchanged.
	//
	// Example:
	//
	//	if info := tool.Describe().CLI; info != nil {
	//		fmt.Println(info.Positional)
	//	}
	Positional []string `json:"positional,omitempty"`
	// Examples keeps omitempty, not omitzero, for the same reason as Positional.
	// It contains detached, typed-decodable argument objects, or nil when
	// none were declared. Reading a report does not repeat their decoding hooks.
	//
	// Example:
	//
	//	if info := tool.Describe().CLI; info != nil {
	//		for _, sample := range info.Examples {
	//			fmt.Println(sample.Description, string(sample.Input))
	//		}
	//	}
	Examples []Example `json:"examples,omitempty"`
}

// cloneCLI detaches owned containers, including each example's JSON bytes.
// A nil report stays nil, distinguishing absence from an invalid empty group.
func cloneCLI(info *CLIInfo) *CLIInfo {
	if info == nil {
		return nil
	}

	report := *info
	report.Positional = slices.Clone(info.Positional)
	report.Examples = slices.Clone(info.Examples)

	for index := range report.Examples {
		report.Examples[index].Input = slices.Clone(report.Examples[index].Input)
	}

	return &report
}

// validateCLI checks structural presentation of a non-nil CLI report against
// the tool's completed input schema.
// It never calls schema Parse, availability policies, or handlers, but typed
// example decoding may run application JSON methods and retain their failures.
func validateCLI[In any](tool ToolInfo) error {
	info := tool.CLI

	if !toolName.MatchString(info.Group) || !toolName.MatchString(info.Operation) {
		return errors.New("CLI group and operation must be nonempty identifiers")
	}

	if !slices.Contains([]string{"", "identity", "health", "routes", "traces", "trace", "logs", "metrics"}, info.Role) {
		return fmt.Errorf("unsupported CLI role %q", info.Role)
	}

	if err := validatePositional(tool.InputSchema, info.Positional); err != nil {
		return err
	}

	for _, example := range info.Examples {
		if err := validateExample[In](example.Input); err != nil {
			return fmt.Errorf("CLI example %q: %w", example.Description, err)
		}
	}

	return nil
}

// validatePositional requires distinct top-level input properties, preserving
// their declared ordering rather than inferring an order from a map.
func validatePositional(document jsontext.Value, names []string) error {
	var schema struct {
		// Properties indexes the final schema's top-level arguments.
		Properties map[string]jsontext.Value `json:"properties"`
	}

	if err := json.Unmarshal(document, &schema); err != nil {
		return err
	}

	seen := make(map[string]bool, len(names))

	for _, name := range names {
		if seen[name] || schema.Properties[name] == nil {
			return fmt.Errorf("CLI positional %q is duplicate or not an input property", name)
		}

		seen[name] = true
	}

	return nil
}

// validateExample checks object shape and strict Go input compatibility only.
// It deliberately avoids Parse, which may depend on context or perform work.
// Ordinary JSON decoding still invokes custom unmarshaling methods; it is not
// a side-effect-free inspection of the input type. Hook errors are preserved.
func validateExample[In any](input jsontext.Value) error {
	if input.Kind() != '{' {
		return errors.New("input must be an object")
	}

	var value In

	return json.Unmarshal(input, &value, json.RejectUnknownMembers(true))
}
