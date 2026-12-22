package validate

import (
	"context"
	"math"
	"reflect"
	"slices"
)

// signed is the set of signed integer types an [IntSchema] accepts.
type signed interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64
}

// unsigned is the set of unsigned integer types a [UintSchema] accepts.
type unsigned interface {
	~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

// floating is the set of float types a [FloatSchema] accepts.
type floating interface {
	~float32 | ~float64
}

// number is any numeric type with an ordering.
type number interface {
	signed | unsigned | floating
}

// numberMin builds the Min rule. param is min in a JSON friendly type.
func numberMin[N number](limit N, param any) func(context.Context, N) error {
	return func(_ context.Context, v N) error {
		if v >= limit {
			return nil
		}

		return Fail("number.min", map[string]any{"min": param})
	}
}

// numberMax builds the Max rule.
func numberMax[N number](limit N, param any) func(context.Context, N) error {
	return func(_ context.Context, v N) error {
		if v <= limit {
			return nil
		}

		return Fail("number.max", map[string]any{"max": param})
	}
}

// numberBetween builds the Between rule.
func numberBetween[N number](low, high N, lowParam, highParam any) func(context.Context, N) error {
	if low > high {
		invalidf("Between(%v, %v): minimum is greater than maximum", low, high)
	}

	return func(_ context.Context, v N) error {
		if v >= low && v <= high {
			return nil
		}

		return Fail("number.between", map[string]any{"min": lowParam, "max": highParam})
	}
}

// numberCompare builds the Gt, Gte, Lt and Lte rules.
func numberCompare[N number](code string, limit N, param any, holds func(v, limit N) bool) func(context.Context, N) error {
	return func(_ context.Context, v N) error {
		if holds(v, limit) {
			return nil
		}

		return Fail(code, map[string]any{"value": param})
	}
}

// numberSign builds the Positive and NonNegative rules.
func numberSign[N number](code string, holds func(v N) bool) func(context.Context, N) error {
	return func(_ context.Context, v N) error {
		if holds(v) {
			return nil
		}

		return Fail(code, nil)
	}
}

// IntSchema validates signed integers, including named types. Construct it
// with [Int] or [IntOf]; every method returns a changed copy.
//
// WARNING: zero counts as absent and skips every rule except Required, so
// an optional schema configured with Min(1) accepts 0. Use Required or Ptr when
// zero is a meaningful value that must be range-checked.
//
// Example:
//
//	schema := validate.Int().Min(1)
//	if err := schema.Validate(context.Background(), 3); err != nil {
//		panic(err)
//	}
type IntSchema[N signed] struct {
	// base retains shared immutable rule state for this concrete schema role.
	base[N]
}

// Int returns a schema for int. Every method returns a changed copy of the
// schema, so a schema stored in a variable can be extended in several places
// without affecting the original. Use [IntOf] for another signed width or a
// named integer type.
//
// Example:
//
//	schema := validate.Int().Positive()
//	if err := schema.Validate(context.Background(), 12); err != nil {
//		panic(err)
//	}
func Int() IntSchema[int] {
	return IntSchema[int]{}
}

// IntOf returns a schema for the signed integer type N, such as int64 or a
// named type declared as type Level int. Registering a rule on a struct field
// requires the field's exact type, so a field of type Level takes
// IntOf[Level](), never Int(); construction reports the mismatch and names this
// constructor.
//
// Example:
//
//	type Level int
//	schema := validate.IntOf[Level]().Positive()
//	if err := schema.Validate(context.Background(), Level(12)); err != nil {
//		panic(err)
//	}
func IntOf[N signed]() IntSchema[N] {
	return IntSchema[N]{}
}

// rtype returns the exact validated Go type. Compilation uses it to reject
// mismatched field registrations without converting the input.
func (schema IntSchema[N]) rtype() reflect.Type {
	return reflect.TypeFor[N]()
}

// compile binds this schema's recorded rules and children to an execution
// node. Construction problems are collected in rep before publication.
func (schema IntSchema[N]) compile(e *env, rep *report, where string) *node {
	typ := reflect.TypeFor[N]()
	n := schema.build(e, rep, where, leafHooks[N]{
		typ: typ,
		get: func(v reflect.Value) N {
			return N(v.Int())
		},
	})

	schema.verifyDefault(n, rep, where)

	return n
}

// Abs replaces a negative value with its absolute value. The minimum
// value of a signed type has no positive counterpart and stays unchanged.
// It is a normalizer: it runs before presence, Default and every rule, in
// the order written.
//
// Example:
//
//	schema := validate.Int().Abs()
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Abs() IntSchema[N] {
	number.base = number.normalize(func(v N) N {
		if v < 0 && -v > 0 {
			return -v
		}

		return v
	})

	return number
}

// Clamp limits the value to the range from low to high. It panics with
// [ErrInvalidSchema] when low is greater than high. It is a normalizer:
// it runs before presence, Default and every rule, in the order written.
//
// Example:
//
//	schema := validate.Int().Clamp(0, 100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Clamp(low, high N) IntSchema[N] {
	if low > high {
		invalidf("Clamp(%v, %v): minimum is greater than maximum", low, high)
	}

	number.base = number.normalize(func(v N) N {
		return min(max(v, low), high)
	})

	return number
}

// Validate checks the input using the same preparation and rules as Parse,
// without returning the prepared value. It returns nil, [Errors], or a custom
// Check error; caller-owned input is not modified.
//
// Example:
//
//	schema := validate.Int()
//	if err := schema.Validate(context.Background(), 3); err != nil {
//		panic(err)
//	}
func (schema IntSchema[N]) Validate(ctx context.Context, v N) error {
	_, err := schema.Parse(ctx, v)

	return err
}

// Parse checks the input and returns its normalized, defaulted result. It
// copies storage before applying schema changes and returns the zero value
// with [Errors] or a custom Check error when validation fails.
//
// Example:
//
//	schema := validate.Int()
//	value, err := schema.Parse(context.Background(), 3)
//	if err != nil {
//		panic(err)
//	}
//	_ = value
func (schema IntSchema[N]) Parse(ctx context.Context, v N) (N, error) {
	return execute(ctx, compileStandalone[N](schema), v)
}

// OneOf accepts only the listed values.
//
// Example:
//
//	schema := validate.Int().OneOf(1, 2, 3)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) OneOf(values ...N) IntSchema[N] {
	number.base = number.addRule(oneOfRule(values, true)).annotate("enum", slices.Clone(values))

	return number
}

// NotOneOf rejects the listed values.
//
// Example:
//
//	schema := validate.Int().NotOneOf(13)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) NotOneOf(values ...N) IntSchema[N] {
	number.base = number.addRule(oneOfRule(values, false))

	return number
}

// Min requires at least limit.
//
// Example:
//
//	schema := validate.Int().Min(1)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Min(limit N) IntSchema[N] {
	number.base = number.addRule(numberMin(limit, int64(limit))).annotate("minimum", int64(limit))

	return number
}

// Max allows at most limit.
//
// Example:
//
//	schema := validate.Int().Max(100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Max(limit N) IntSchema[N] {
	number.base = number.addRule(numberMax(limit, int64(limit))).annotate("maximum", int64(limit))

	return number
}

// Between requires a value from low to high, inclusive.
//
// Example:
//
//	schema := validate.Int().Between(1, 100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Between(low, high N) IntSchema[N] {
	number.base = number.addRule(numberBetween(low, high, int64(low), int64(high))).
		annotate("minimum", int64(low)).annotate("maximum", int64(high))

	return number
}

// Gt requires a value greater than limit.
//
// Example:
//
//	schema := validate.Int().Gt(1)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Gt(limit N) IntSchema[N] {
	number.base = number.addRule(numberCompare("number.gt", limit, int64(limit), func(v, l N) bool {
		return v > l
	})).annotate("exclusiveMinimum", int64(limit))

	return number
}

// Gte requires a value greater than or equal to limit.
//
// Example:
//
//	schema := validate.Int().Gte(1)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Gte(limit N) IntSchema[N] {
	number.base = number.addRule(numberCompare("number.gte", limit, int64(limit), func(v, l N) bool {
		return v >= l
	})).annotate("minimum", int64(limit))

	return number
}

// Lt requires a value less than limit.
//
// Example:
//
//	schema := validate.Int().Lt(100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Lt(limit N) IntSchema[N] {
	number.base = number.addRule(numberCompare("number.lt", limit, int64(limit), func(v, l N) bool {
		return v < l
	})).annotate("exclusiveMaximum", int64(limit))

	return number
}

// Lte requires a value less than or equal to limit.
//
// Example:
//
//	schema := validate.Int().Lte(100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Lte(limit N) IntSchema[N] {
	number.base = number.addRule(numberCompare("number.lte", limit, int64(limit), func(v, l N) bool {
		return v <= l
	})).annotate("maximum", int64(limit))

	return number
}

// Positive requires a value greater than zero.
//
// Example:
//
//	schema := validate.Int().Positive()
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) Positive() IntSchema[N] {
	number.base = number.addRule(numberSign("number.positive", func(v N) bool {
		return v > 0
	})).annotate("exclusiveMinimum", 0)

	return number
}

// NonNegative requires a value of zero or more.
//
// Example:
//
//	schema := validate.Int().NonNegative()
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) NonNegative() IntSchema[N] {
	number.base = number.addRule(numberSign("number.non_negative", func(v N) bool {
		return v >= 0
	})).annotate("minimum", 0)

	return number
}

// MultipleOf requires a multiple of a strictly positive factor; validated
// values may be negative. Zero retains its immediate ErrInvalidSchema panic.
// A negative factor records a sticky construction diagnostic: Struct aggregates
// it with field errors, standalone execution panics with ErrInvalidSchema, and
// JSONSchema returns an error wrapping that sentinel. The chain still completes.
//
// Example:
//
//	schema := validate.Int().MultipleOf(5)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) MultipleOf(factor N) IntSchema[N] {
	if factor == 0 {
		invalidf("MultipleOf(0) is not defined")
	}

	if factor < 0 {
		number.base = number.problemf("MultipleOf(%v): factor must be positive", factor)

		return number
	}

	number.base = number.addRule(func(_ context.Context, v N) error {
		if v%factor == 0 {
			return nil
		}

		return Fail("number.multiple_of", map[string]any{"multiple": int64(factor)})
	}).annotate("multipleOf", int64(factor))

	return number
}

// UintSchema validates unsigned integers, including named types. Construct it
// with [Uint] or [UintOf]; every method returns a changed copy.
//
// WARNING: zero counts as absent and skips every rule except Required, so
// an optional schema configured with Min(1) accepts 0. Use Required or Ptr when
// zero is a meaningful value that must be range-checked.
//
// Example:
//
//	schema := validate.Uint().Max(9)
//	if err := schema.Validate(context.Background(), 3); err != nil {
//		panic(err)
//	}
type UintSchema[N unsigned] struct {
	// base retains shared immutable rule state for this concrete schema role.
	base[N]
}

// Uint returns a schema for uint. Every method returns a changed copy of the
// schema, so a schema stored in a variable can be extended in several places
// without affecting the original. Use [UintOf] for another unsigned width or a
// named unsigned type.
//
// Example:
//
//	schema := validate.Uint().Max(9)
//	if err := schema.Validate(context.Background(), 3); err != nil {
//		panic(err)
//	}
func Uint() UintSchema[uint] {
	return UintSchema[uint]{}
}

// UintOf returns a schema for the unsigned integer type N, such as uint64 or a
// named type declared as type Port uint16. Registering a rule on a struct field
// requires the field's exact type, so a field of type Port takes
// UintOf[Port](), never Uint(); construction reports the mismatch and names
// this constructor.
//
// Example:
//
//	type Port uint16
//	schema := validate.UintOf[Port]().Min(1)
//	if err := schema.Validate(context.Background(), Port(80)); err != nil {
//		panic(err)
//	}
func UintOf[N unsigned]() UintSchema[N] {
	return UintSchema[N]{}
}

// rtype returns the exact validated Go type. Compilation uses it to reject
// mismatched field registrations without converting the input.
func (schema UintSchema[N]) rtype() reflect.Type {
	return reflect.TypeFor[N]()
}

// compile binds this schema's recorded rules and children to an execution
// node. Construction problems are collected in rep before publication.
func (schema UintSchema[N]) compile(e *env, rep *report, where string) *node {
	typ := reflect.TypeFor[N]()
	n := schema.build(e, rep, where, leafHooks[N]{
		typ: typ,
		get: func(v reflect.Value) N {
			return N(v.Uint())
		},
	})

	schema.verifyDefault(n, rep, where)

	return n
}

// Clamp limits the value to the range from low to high. It panics with
// [ErrInvalidSchema] when low is greater than high. It is a normalizer:
// it runs before presence, Default and every rule, in the order written.
//
// Example:
//
//	schema := validate.Uint().Clamp(0, 100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) Clamp(low, high N) UintSchema[N] {
	if low > high {
		invalidf("Clamp(%v, %v): minimum is greater than maximum", low, high)
	}

	number.base = number.normalize(func(v N) N {
		return min(max(v, low), high)
	})

	return number
}

// Validate checks the input using the same preparation and rules as Parse,
// without returning the prepared value. It returns nil, [Errors], or a custom
// Check error; caller-owned input is not modified.
//
// Example:
//
//	schema := validate.Uint()
//	if err := schema.Validate(context.Background(), 3); err != nil {
//		panic(err)
//	}
func (schema UintSchema[N]) Validate(ctx context.Context, v N) error {
	_, err := schema.Parse(ctx, v)

	return err
}

// Parse checks the input and returns its normalized, defaulted result. It
// copies storage before applying schema changes and returns the zero value
// with [Errors] or a custom Check error when validation fails.
//
// Example:
//
//	schema := validate.Uint()
//	value, err := schema.Parse(context.Background(), 3)
//	if err != nil {
//		panic(err)
//	}
//	_ = value
func (schema UintSchema[N]) Parse(ctx context.Context, v N) (N, error) {
	return execute(ctx, compileStandalone[N](schema), v)
}

// OneOf accepts only the listed values.
//
// Example:
//
//	schema := validate.Uint().OneOf(1, 2, 3)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) OneOf(values ...N) UintSchema[N] {
	number.base = number.addRule(oneOfRule(values, true)).annotate("enum", slices.Clone(values))

	return number
}

// NotOneOf rejects the listed values.
//
// Example:
//
//	schema := validate.Uint().NotOneOf(13)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) NotOneOf(values ...N) UintSchema[N] {
	number.base = number.addRule(oneOfRule(values, false))

	return number
}

// Min requires at least limit.
//
// Example:
//
//	schema := validate.Uint().Min(1)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) Min(limit N) UintSchema[N] {
	number.base = number.addRule(numberMin(limit, uint64(limit))).annotate("minimum", uint64(limit))

	return number
}

// Max allows at most limit.
//
// Example:
//
//	schema := validate.Uint().Max(100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) Max(limit N) UintSchema[N] {
	number.base = number.addRule(numberMax(limit, uint64(limit))).annotate("maximum", uint64(limit))

	return number
}

// Between requires a value from low to high, inclusive.
//
// Example:
//
//	schema := validate.Uint().Between(1, 100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) Between(low, high N) UintSchema[N] {
	number.base = number.addRule(numberBetween(low, high, uint64(low), uint64(high))).
		annotate("minimum", uint64(low)).annotate("maximum", uint64(high))

	return number
}

// Gt requires a value greater than limit.
//
// Example:
//
//	schema := validate.Uint().Gt(1)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) Gt(limit N) UintSchema[N] {
	number.base = number.addRule(numberCompare("number.gt", limit, uint64(limit), func(v, l N) bool {
		return v > l
	})).annotate("exclusiveMinimum", uint64(limit))

	return number
}

// Gte requires a value greater than or equal to limit.
//
// Example:
//
//	schema := validate.Uint().Gte(1)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) Gte(limit N) UintSchema[N] {
	number.base = number.addRule(numberCompare("number.gte", limit, uint64(limit), func(v, l N) bool {
		return v >= l
	})).annotate("minimum", uint64(limit))

	return number
}

// Lt requires a value less than limit.
//
// Example:
//
//	schema := validate.Uint().Lt(100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) Lt(limit N) UintSchema[N] {
	number.base = number.addRule(numberCompare("number.lt", limit, uint64(limit), func(v, l N) bool {
		return v < l
	})).annotate("exclusiveMaximum", uint64(limit))

	return number
}

// Lte requires a value less than or equal to limit.
//
// Example:
//
//	schema := validate.Uint().Lte(100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) Lte(limit N) UintSchema[N] {
	number.base = number.addRule(numberCompare("number.lte", limit, uint64(limit), func(v, l N) bool {
		return v <= l
	})).annotate("maximum", uint64(limit))

	return number
}

// Positive requires a value greater than zero.
//
// Example:
//
//	schema := validate.Uint().Positive()
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) Positive() UintSchema[N] {
	number.base = number.addRule(numberSign("number.positive", func(v N) bool {
		return v > 0
	})).annotate("exclusiveMinimum", 0)

	return number
}

// NonNegative is always satisfied by unsigned values and exists for
// symmetry with the other number schemas.
//
// Example:
//
//	schema := validate.Uint().NonNegative()
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) NonNegative() UintSchema[N] {
	return number
}

// MultipleOf requires a multiple of factor, which must not be zero.
//
// Example:
//
//	schema := validate.Uint().MultipleOf(5)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) MultipleOf(factor N) UintSchema[N] {
	if factor == 0 {
		invalidf("MultipleOf(0) is not defined")
	}

	number.base = number.addRule(func(_ context.Context, v N) error {
		if v%factor == 0 {
			return nil
		}

		return Fail("number.multiple_of", map[string]any{"multiple": uint64(factor)})
	}).annotate("multipleOf", uint64(factor))

	return number
}

// FloatSchema validates floating point numbers, including named types. Construct
// it with [Float] or [FloatOf]; every method returns a changed copy.
//
// WARNING: zero counts as absent and skips every rule except Required, so
// an optional schema configured with Min(1) accepts 0. Use Required or Ptr when
// zero is a meaningful value that must be range-checked. NaN input fails every
// range rule. Numeric bounds and MultipleOf factors must be finite. Non-finite
// arguments record sticky construction diagnostics; Struct aggregates them,
// standalone execution panics with ErrInvalidSchema, and JSONSchema returns an
// error wrapping that sentinel, even after a later finite setting.
// Exported bounds retain N's JSON encoding precision: a float32 bound of 0.1
// is emitted as 0.1, not as the widened binary64 decimal. Runtime comparisons
// and existing numeric diagnostic parameter types are unchanged.
//
// Example:
//
//	schema := validate.Float().Min(0)
//	if err := schema.Validate(context.Background(), 1.5); err != nil {
//		panic(err)
//	}
type FloatSchema[N floating] struct {
	// base retains shared immutable rule state for this concrete schema role.
	base[N]
}

// Float returns a schema for float64. Every method returns a changed copy of the
// schema, so a schema stored in a variable can be extended in several places
// without affecting the original. Use [FloatOf] for float32 or a named
// floating-point type.
//
// Example:
//
//	schema := validate.Float().Min(0)
//	if err := schema.Validate(context.Background(), 1.5); err != nil {
//		panic(err)
//	}
func Float() FloatSchema[float64] {
	return FloatSchema[float64]{}
}

// FloatOf returns a schema for the floating-point type N, such as float32 or a
// named type declared as type Ratio float64. Registering a rule on a struct
// field requires the field's exact type, so a field of type Ratio takes
// FloatOf[Ratio](), never Float(); construction reports the mismatch and names
// this constructor.
//
// Example:
//
//	type Ratio float64
//	schema := validate.FloatOf[Ratio]().Max(10)
//	if err := schema.Validate(context.Background(), Ratio(1.5)); err != nil {
//		panic(err)
//	}
func FloatOf[N floating]() FloatSchema[N] {
	return FloatSchema[N]{}
}

// rtype returns the exact validated Go type. Compilation uses it to reject
// mismatched field registrations without converting the input.
func (schema FloatSchema[N]) rtype() reflect.Type {
	return reflect.TypeFor[N]()
}

// compile binds this schema's recorded rules and children to an execution
// node. Construction problems are collected in rep before publication.
func (schema FloatSchema[N]) compile(e *env, rep *report, where string) *node {
	typ := reflect.TypeFor[N]()
	n := schema.build(e, rep, where, leafHooks[N]{
		typ: typ,
		get: func(v reflect.Value) N {
			return N(v.Float())
		},
	})

	schema.verifyDefault(n, rep, where)

	return n
}

// Abs replaces the value with its absolute value. It is a normalizer: it
// runs before presence, Default and every rule, in the order written.
//
// Example:
//
//	schema := validate.Float().Abs()
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Abs() FloatSchema[N] {
	number.base = number.normalize(func(v N) N {
		return N(math.Abs(float64(v)))
	})

	return number
}

// Round rounds the value to the given number of decimal places, halves
// away from zero. It panics with [ErrInvalidSchema] when places is
// negative. NaN, infinities and values too large to scale are unchanged.
// It is a normalizer, see Abs.
//
// Example:
//
//	schema := validate.Float().Round(2)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Round(places int) FloatSchema[N] {
	if places < 0 {
		invalidf("Round(%d): places is negative", places)
	}

	scale := math.Pow10(places)

	number.base = number.normalize(func(v N) N {
		scaled := float64(v) * scale

		if math.IsInf(scaled, 0) || math.IsNaN(scaled) {
			return v
		}

		return N(math.Round(scaled) / scale)
	})

	return number
}

// Clamp limits the value to the range from low to high. It panics with
// [ErrInvalidSchema] when low is greater than high. It is a normalizer:
// it runs before presence, Default and every rule, in the order written.
//
// Example:
//
//	schema := validate.Float().Clamp(0, 100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Clamp(low, high N) FloatSchema[N] {
	if low > high {
		invalidf("Clamp(%v, %v): minimum is greater than maximum", low, high)
	}

	number.base = number.normalize(func(v N) N {
		return min(max(v, low), high)
	})

	return number
}

// Validate checks the input using the same preparation and rules as Parse,
// without returning the prepared value. It returns nil, [Errors], or a custom
// Check error; caller-owned input is not modified.
//
// Example:
//
//	schema := validate.Float()
//	if err := schema.Validate(context.Background(), 3.5); err != nil {
//		panic(err)
//	}
func (schema FloatSchema[N]) Validate(ctx context.Context, v N) error {
	_, err := schema.Parse(ctx, v)

	return err
}

// Parse checks the input and returns its normalized, defaulted result. It
// copies storage before applying schema changes and returns the zero value
// with [Errors] or a custom Check error when validation fails.
//
// Example:
//
//	schema := validate.Float()
//	value, err := schema.Parse(context.Background(), 3.5)
//	if err != nil {
//		panic(err)
//	}
//	_ = value
func (schema FloatSchema[N]) Parse(ctx context.Context, v N) (N, error) {
	return execute(ctx, compileStandalone[N](schema), v)
}

// OneOf accepts only the listed values.
//
// Example:
//
//	schema := validate.Float().OneOf(1, 2.5)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) OneOf(values ...N) FloatSchema[N] {
	number.base = number.addRule(oneOfRule(values, true)).annotate("enum", slices.Clone(values))

	return number
}

// NotOneOf rejects the listed values.
//
// Example:
//
//	schema := validate.Float().NotOneOf(13)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) NotOneOf(values ...N) FloatSchema[N] {
	number.base = number.addRule(oneOfRule(values, false))

	return number
}

// Min requires at least limit. The bound must be finite; FloatSchema documents
// how invalid bounds are recorded and reported without stopping the chain.
//
// Example:
//
//	schema := validate.Float().Min(0.5)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Min(limit N) FloatSchema[N] {
	number.base = number.addRule(numberMin(limit, float64(limit))).annotate("minimum", limit)

	return number
}

// Max allows at most limit. The bound must be finite; FloatSchema documents
// how invalid bounds are recorded and reported without stopping the chain.
//
// Example:
//
//	schema := validate.Float().Max(100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Max(limit N) FloatSchema[N] {
	number.base = number.addRule(numberMax(limit, float64(limit))).annotate("maximum", limit)

	return number
}

// Between requires a value from low to high, inclusive. Both bounds must be
// finite; FloatSchema documents how non-finite bounds are recorded and reported.
// A reversed range retains its immediate ErrInvalidSchema panic.
//
// Example:
//
//	schema := validate.Float().Between(0.5, 100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Between(low, high N) FloatSchema[N] {
	number.base = number.addRule(numberBetween(low, high, float64(low), float64(high))).
		annotate("minimum", low).annotate("maximum", high)

	return number
}

// Gt requires a value greater than limit. The bound must be finite;
// FloatSchema documents how invalid bounds are recorded and reported.
//
// Example:
//
//	schema := validate.Float().Gt(1)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Gt(limit N) FloatSchema[N] {
	number.base = number.addRule(numberCompare("number.gt", limit, float64(limit), func(v, l N) bool {
		return v > l
	})).annotate("exclusiveMinimum", limit)

	return number
}

// Gte requires a value greater than or equal to limit. The bound must be finite;
// FloatSchema documents how invalid bounds are recorded and reported.
//
// Example:
//
//	schema := validate.Float().Gte(1)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Gte(limit N) FloatSchema[N] {
	number.base = number.addRule(numberCompare("number.gte", limit, float64(limit), func(v, l N) bool {
		return v >= l
	})).annotate("minimum", limit)

	return number
}

// Lt requires a value less than limit. The bound must be finite;
// FloatSchema documents how invalid bounds are recorded and reported.
//
// Example:
//
//	schema := validate.Float().Lt(100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Lt(limit N) FloatSchema[N] {
	number.base = number.addRule(numberCompare("number.lt", limit, float64(limit), func(v, l N) bool {
		return v < l
	})).annotate("exclusiveMaximum", limit)

	return number
}

// Lte requires a value less than or equal to limit. The bound must be finite;
// FloatSchema documents how invalid bounds are recorded and reported.
//
// Example:
//
//	schema := validate.Float().Lte(100)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Lte(limit N) FloatSchema[N] {
	number.base = number.addRule(numberCompare("number.lte", limit, float64(limit), func(v, l N) bool {
		return v <= l
	})).annotate("maximum", limit)

	return number
}

// Positive requires a value greater than zero.
//
// Example:
//
//	schema := validate.Float().Positive()
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) Positive() FloatSchema[N] {
	number.base = number.addRule(numberSign("number.positive", func(v N) bool {
		return v > 0
	})).annotate("exclusiveMinimum", 0)

	return number
}

// NonNegative requires a value of zero or more.
//
// Example:
//
//	schema := validate.Float().NonNegative()
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) NonNegative() FloatSchema[N] {
	number.base = number.addRule(numberSign("number.non_negative", func(v N) bool {
		return v >= 0
	})).annotate("minimum", 0)

	return number
}

// MultipleOf requires a multiple of a finite, strictly positive factor;
// validated values may be negative. Zero retains its immediate ErrInvalidSchema
// panic. Negative and non-finite factors record sticky construction diagnostics:
// Struct aggregates them, standalone execution panics with ErrInvalidSchema,
// and JSONSchema returns an error wrapping that sentinel. The chain still completes.
// The check divides the shortest decimal JSON encodings of value and factor
// exactly and requires an integer quotient, as JSON Schema does. No epsilon is
// applied: a nearby decimal nonmultiple is rejected. Float32 retains its own
// encoding precision rather than being widened before decimal interpretation.
//
// Example:
//
//	schema := validate.Float().MultipleOf(0.5)
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) MultipleOf(factor N) FloatSchema[N] {
	if factor == 0 {
		invalidf("MultipleOf(0) is not defined")
	}

	if factor < 0 {
		number.base = number.problemf("MultipleOf(%v): factor must be positive", factor)

		return number
	}

	if math.IsNaN(float64(factor)) || math.IsInf(float64(factor), 0) {
		number.base = number.problemf("multipleOf(%v): bound must be finite", factor)

		return number
	}

	number.base = number.addRule(func(_ context.Context, v N) error {
		if decimalMultiple(float64(v), float64(factor), reflect.TypeFor[N]().Bits()) {
			return nil
		}

		return Fail("number.multiple_of", map[string]any{"multiple": factor})
	}).annotate("multipleOf", factor)

	return number
}
