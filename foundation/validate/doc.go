// Package validate provides type-safe validation with translated messages and
// errors keyed by JSON Pointer. It depends only on the standard library.
//
// # Construction and execution
//
// A schema is an immutable value. Every method on it records one rule, setting
// or normalizer and returns a changed copy, so a schema is built by chaining
// methods on a constructor and finished as soon as the chain ends. Construct
// schemas once, then share them between concurrent Validate, Parse and
// JSONSchema calls. Because copies never share storage, any schema can be kept
// as a base and extended into several siblings without one affecting the other.
//
// Example:
//
//	type Signup struct {
//		Email, Password, Confirm, Plan string
//	}
//
//	schema := validate.Struct[Signup]({
//		"Email":    validate.String().Trim().Required().Email(),
//		"Password": validate.String().Required().Min(12),
//		"Confirm":  validate.String().EqField("Password"),
//		"Plan":     validate.String().OneOf("free", "pro").Default("free"),
//	})
//
//	input := Signup{
//		Email:    "ada@example.com",
//		Password: "correct horse",
//		Confirm:  "correct horse",
//	}
//	value, err := schema.Parse(context.Background(), input)
//	if err != nil {
//		panic(err)
//	}
//	fmt.Println(value.Plan)
//
// Struct takes a [Fields] map from Go field name to [Rule]; every schema is a
// Rule. Struct-level rules such as Check, When and the conditional Required
// family are methods on the returned [StructSchema]. Containers take their
// children as values: Slice(element), Map(keys, values) and Ptr(inner), where
// element, keys, values and inner are schemas, so a child is configured with
// the same chain as a top-level schema. Unregistered struct fields and omitted
// collection children receive no validation. Struct, Slice, Map and Ptr copy
// the schemas and containers they are given, so changing a Fields map or a
// reused schema afterwards cannot change a published schema. Named adapts one
// compatible container schema to a named Go container type, and InferSchema may
// contribute type-only documentation, but never supplies missing child
// validators. FromJSONSchema returns a separate decoded-JSON validator, not a
// Schema[T] that Struct accepts.
//
// String, Int, Uint, Float and Bool validate the built-in types string, int,
// uint, float64 and bool. StringOf, IntOf, UintOf, FloatOf and BoolOf do the
// same for a named type, for example StringOf[Plan](). Time, Any and File have
// fixed types; Text supports types with text marshaling and unmarshaling
// methods, including Duration. Struct and child definitions require the exact
// Go type, not a conversion, so a field of a named string type needs StringOf
// and the mismatch error names the constructor to use.
// Duration encodes Go duration text; plain time.Duration is not JSON-compatible.
// Duration and StringSchema.Duration export the custom "go-duration" format.
// FromJSONSchema enforces that format with time.ParseDuration; the standard
// "duration" format instead uses the incompatible RFC 3339 Appendix A grammar.
// Named adapts an existing slice or map schema to an identical named container,
// preserving source rules and input ownership without introducing a separate
// family of collection schemas.
// Infer recognizes JSONTypeProvider's explicit native container declaration;
// custom marshalers without that opt-in remain unconstrained metadata.
//
// StringSchema.URL requires an absolute URL with a host and an allowed scheme,
// compared case-insensitively. The default schemes are http and https. An explicit
// list replaces them and is copied when URL is called. Empty
// entries do not permit relative or scheme-relative references; an empty list
// selects the defaults. Like other ordinary rules, URL skips absent strings.
//
// # Presence, defaults and normalization
//
// Scalar zero values, nil pointers and nil collections are absent. An allocated
// empty collection and an allocated pointer to zero are present. A time.Time
// is absent at the zero instant, regardless of its location. Optional absent
// values skip value constraints. Slice elements, map keys/values and nonnil
// pointer pointees are forced present, so their zero values are checked.
// For example, an optional integer with Min(1) accepts zero; use Required or
// a pointer when zero must be range-checked. Prefer Accepted or Declined for
// boolean intent. Struct always checks registered fields; Ptr makes it optional.
//
// Default fills an absent value. Required and Default cannot be combined.
// Struct checks each registered default against its schema during construction.
// Unconditional normalizers and defaults in reachable nested validated fields
// run before conditions, regardless of Go field order. Nil intermediate pointers
// are not allocated, except by explicit pointer defaults. A promoted field
// behind a nil embedded pointer is checked as zero without normalization.
//
// Normalizers run before presence, defaults and rules, in their own call order.
// String Trim, ToLower, ToUpper, TrimPrefix, TrimSuffix and Truncate; numeric
// Abs, Clamp and Round; Time UTC; slice Sort, Filter, Reject, RejectZero and
// Dedupe; and custom Normalize functions change values. Element and pointee
// normalization precedes collection normalization. Diagnostics use normalized
// indexes. Map keys cannot be normalized because that would change identity.
// Parse copies struct values, pointees and collection storage before changes;
// it never mutates caller-owned input. Functions, captures and arbitrary default
// objects retain application ownership. Custom functions must not mutate inputs
// or data reachable from them. Validate and Parse agree on pass or fail.
//
// # Conditions and field paths
//
// A [Condition] is an immutable value recording a pure read-only observation of
// the nearest enclosing struct. Eq, NotEq, In, NotIn, Present, Absent and the
// generic If build conditions; And, Or and Not combine them. A condition drives
// RequiredIf, RequiredUnless, ProhibitedIf, ProhibitedUnless and ExcludeIf, and
// When(condition, rule) applies a rule of the same type only when it holds. The
// same value can be shared by any number of fields. Paths are resolved against
// the enclosing struct when Struct is built, so a condition is only checked
// there. If requires the exact enclosing struct type. Conditions never change
// values or emit diagnostics.
//
// Paths use dot-separated Go field names through structs and pointer-to-struct
// fields, including promoted fields. JSON names, collection indexes, map keys
// and parent selectors are not supported. Binding checks path and value types
// at construction. Nil intermediate pointers make the observation absent without
// allocation. Eq, NotEq, In and NotIn return false for unresolved paths; explicit
// Not complements that false result. Direct scalar zeros compare normally.
// Present distinguishes nil from allocated empty collections and zero pointees.
//
// EqField, NeField, numeric field comparisons and time field comparisons use the
// same resolver and exact type checks. An unreachable comparison target fails
// rather than silently comparing a fabricated zero. RequiredWith variants use
// the same presence semantics. ExcludeIf clears its value and later rules skip
// it. When and exclusions remain order-sensitive after unconditional preparation.
//
// # Collections
//
// Slice and map schemas offer Contains, Every, UniqueBy and CountWhere. Predicates
// receive exact index/value or key/value pairs and must be pure. Every reports
// every failing entry. UniqueBy reports each duplicate with the first conflicting
// key or index; map traversal and diagnostics use sorted diagnostic-name order.
// Encodable keys use their JSON-v2 object names, including custom JSON or text
// marshaling. Other Go keys retain fmt.Sprint names. Colliding names share a
// pointer without losing violations; their relative order is unspecified.
// Map Has, HasAny and HasAll test key existence even when stored values are zero.
// Empty key lists make HasAny false and HasAll true. Nil optional collections
// skip assertions; present empty collections fail Contains and pass Every and
// uniqueness. CountWhere checks a real zero count with forced presence. Its
// count schema accepts pure integer constraints only: no defaults, normalization,
// presence, conditions, field references, exclusions or Check functions.
// The package-level Contains, Every, UniqueBy, CountWhere, Has, HasAny and
// HasAll build the same pure collection observations as conditions on typed paths.
//
// # Failures and construction errors
//
// Rules run in declaration order; Bail stops a value after its first failure.
// Check returns Fail for a validation failure, At for an object field failure,
// or an operational error that propagates unchanged. Errors maps JSON Pointers
// to Violation records with stable codes, parameters and localized messages.
// Errors.All iterates deterministically. Pointers use encoding/json/v2 field
// names and RFC 6901 escaping. Registration and path selectors use Go names.
// Cancellation stops between rules and child values and discards partial
// results. An earlier operational error retains precedence over cancellation.
//
// Fail and At capture acyclic slices, arrays and string-keyed maps recursively,
// including containers reached through interfaces. Named container and scalar
// types and nil-versus-empty distinctions are preserved. Engine-created
// violations detach supported containers before rendering and publication,
// including built-in and imported enum/const parameters. Errors.Localize copies
// them again, even for unknown codes whose messages stay unchanged.
// Struct fields, pointers and non-string-keyed maps are not traversed; native
// objects, functions and captures retain application ownership. This is not a
// general object deep copy or JSON conversion. Errors.Add retains supplied
// parameters, and Errors.All yields borrowed violation slices and parameters.
// Do not mutate shared diagnostics or opaque objects concurrently with readers.
// Parameters need to be JSON-serializable only if the diagnostics will be encoded.
//
// Construction mistakes are not user-input violations. A chain method records
// them on the schema, and Struct reports every recorded rule and registration
// problem together when it is built, sorted by Go field name. Recorded problems
// survive later methods and copies. Examples include negative string lengths,
// negative MultipleOf factors, non-finite floating constraint bounds and factors,
// nil child schemas, wrong field types, unknown fields and invalid field paths.
// Some methods reject immediately: MultipleOf(0), for example, panics where it
// is called. Application panics in functions passed to Check propagate.
//
// Standalone Parse and Validate on invalid explicit definitions panic with an
// error wrapping ErrInvalidSchema during compilation. JSONSchema instead returns
// nil bytes and an error wrapping that sentinel. Omitted collection child rules
// are valid; a zero unconstructed composite schema is not. In particular, a zero
// StructSchema is invalid even when adapted with Ptr. Use Struct[T](nil) for a
// valid definition with no registered fields. InferSchema returns inference errors from
// its execution and export methods rather than panicking.
//
// # JSON Schema and localization
//
// JSONSchema renders a deterministic 2020-12 subset. Describe adds an annotation,
// never an error override. Runtime functions, normalization, conditions and
// cross-field rules are omitted instead of being misrepresented. Their definitions
// are still checked: export does not run Check, Normalize, condition or collection
// predicates, or verify defaults against rules.
// Default annotations retain the supplied value without normalization. Repeated
// annotations use the last value while runtime rules accumulate; Go absence
// semantics and numeric representation also prevent a general lossless round trip.
// Encoding failures return nil bytes and preserve the encoder's error cause.
//
// Infer derives type-only documentation without adding runtime constraints.
// FromJSONSchema validates decoded JSON using the supported subset and rejects
// unknown keywords. A pattern keyword must be a string: null, booleans, numbers,
// arrays and objects return an error wrapping ErrInvalidSchema with the keyword's
// JSON Pointer.
// An empty string is a valid pattern. Patterns use Go regular expressions, not
// necessarily the ECMA 262 syntax used by another JSON Schema consumer.
// The decoded-JSON validator's runtime copying and traversal respect context
// cancellation. Oversized arrays report size errors without traversing contents.
// uniqueItems uses exact structural keys; input must be finite and acyclic.
// Bound untrusted input bytes, nesting and cardinality. JSON presence semantics
// differ from Go zero absence.
//
// Messages use Catalog and locale values from NewCatalogContext and
// NewLocaleContext. Lookup tries the locale, its base language, the catalog
// default and its base language, built-in English, then the code. Templates use
// {param} placeholders.
// English returns a mutable copy; Errors.Localize rerenders existing violations.
// NewClockContext replaces the clock behind Future and Past. The package keeps
// no global mutable configuration.
package validate
