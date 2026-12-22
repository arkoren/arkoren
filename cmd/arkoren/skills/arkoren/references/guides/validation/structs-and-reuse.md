---
title: Structs and Reuse
description: Compose exact-type field rules, nested objects, shared policies, and optional pointer values.
order: 30
summary:
  - Register selected fields and reuse policies without modifying the source schema.
  - Validate nested objects and distinguish omitted values from explicit zeros.
  - Respect exact-type and child-definition boundaries when composing schemas.
---

# Structs and Reuse

A form can share an email policy with other forms while imposing its own
requirements. Use `Struct` to select the fields to validate, and extend a stored schema to
reuse its policy. Neither operation infers rules for unregistered fields.

Examples import `arkoren.dev/foundation/validate` and use an existing
`context.Context` named `ctx`. The [overview](overview.md) covers execution.

## Select Fields

Register the Go name even when your JSON name differs:

```go
type Contact struct {
	EmailAddress string `json:"email"`
}
contact := validate.Struct[Contact]({
	"EmailAddress": validate.String().Required().Email(),
})
```

An email failure uses `/email`. The schema must match the field's
exact Go type: a named string type requires `StringOf[Name]()`.
Fields run in Go struct order, not registration order.

`Struct[Contact]()` is a valid schema with no registered fields. A zero
`StructSchema[Contact]` is uninitialized and invalid, including through `Ptr`.
Unknown or duplicate registrations, wrong schema types, and bad paths are
[definition errors](errors.md#definition-errors).

## Reuse Policies

Every method returns a changed copy, so a stored schema can be extended in
several places without affecting the original. Define cleanup and syntax once,
leaving requiredness to each form:

```go
email := validate.String().Trim().Email()
```

For the `Contact` type above, this alternative construction adds a requirement
without changing `email`:

```go
contact := validate.Struct[Contact]({
	"EmailAddress": email.Required(),
})
```

Here `email` is unchanged: `Required()` returned a new schema. The same pattern
works for the element, key and value schemas of collections and for the pointee
of `Ptr`. To share a group of settings, keep the stored schema and extend it
where it is used:

```go
policy := validate.String().Trim().Max(80)
name := policy.Required()
```

The settings accumulate in call order, and application function panics
propagate.

## Nest Objects

A nested value object can declare its own selected fields inline:

```go
type Address struct {
	City string `json:"city"`
}
type Customer struct {
	Address Address `json:"address"`
}
customer := validate.Struct[Customer]({
	"Address": validate.Struct[Address]({
		"City": validate.String().Required(),
	}),
})
```

`Customer{}` fails at `/address/city`: a nested value struct checks its fields
even when every field is zero. Make the address a pointer if nil should skip
the entire child schema.

Promoted fields behind a nil embedded pointer are checked as zero values.
Their `Required` rules can fail, but normalizers and defaults do not allocate
the missing intermediate pointer. Nested paths likewise never allocate merely
to reach a field.

## Explicit Zero Values

An update may omit its retry limit or explicitly set it to zero to disable
retries. A pointer preserves those two states:

```go
type Update struct {
	Retries *int `json:"retries"`
}
update := validate.Struct[Update]({
	"Retries": validate.Ptr(validate.Int().Between(0, 10)),
})
```

Nil passes without checking the pointee. A pointer to zero is supplied and
passes the range; a pointer to -1 fails. Add `Required()` to the `Ptr` schema to reject nil.
A plain pointer does not distinguish a missing JSON member from explicit null:
both decode to nil.

## Pointer Schemas

Use `Ptr` when a standalone policy already exists and you need its pointer form:

```go
count := validate.Int().Min(1)
quantity := validate.Ptr(count).Required()
```

`quantity` accepts `*int`: nil fails presence and a pointer to zero fails the
minimum. `PtrSchema.Default` takes a pointee value, not a pointer. Pointee rules
go in the schema you pass to `Ptr`; pointer-level checks receive `*T` instead of `T`.

## Reuse Boundaries

A child schema must have the exact value type of its field, element, key or
pointee. A named string type needs `StringOf[Name]()`, not `String()`. An
inferred schema can contribute type-only documentation, but never missing child
validation. The decoded-JSON importer is a separate API, not an interchangeable
typed schema.

Schema-level rules accumulate. A schema keeps the element, key and value schemas
it was built with: extending it adds rules but does not replace them, so build a
new `Slice` or `Map` to change a child policy. `Struct` field registrations are
fixed at construction, and an unknown or repeated field name is a
[definition error](errors.md#definition-errors).

A complete pointer schema can replace only a genuinely unconfigured scalar
adapter; it cannot discard a configured or composite pointee. For named slices
and maps, use the explicit [named-container adapter](collections.md#named-containers).

Schemas copy the lists you pass them, not arbitrary defaults or function
captures. Keep shared state immutable or synchronized, and never mutate
caller-owned nested data inside a callback.

For exact composition contracts, see the
[`validate` API reference](https://pkg.go.dev/arkoren.dev/foundation/validate).
