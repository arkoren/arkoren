package validate

// GtField requires a value greater than the sibling field of the same type.
//
// Example:
//
//	type Bounds struct {
//		Low, High int
//	}
//	schema := validate.Struct[Bounds]({
//		"High": validate.Int().GtField("Low"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) GtField(field string) IntSchema[N] {
	number.base = number.relate(relGt, field)

	return number
}

// GteField requires a value greater than or equal to the sibling field.
//
// Example:
//
//	type Bounds struct {
//		Low, High int
//	}
//	schema := validate.Struct[Bounds]({
//		"High": validate.Int().GteField("Low"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) GteField(field string) IntSchema[N] {
	number.base = number.relate(relGte, field)

	return number
}

// LtField requires a value less than the sibling field.
//
// Example:
//
//	type Bounds struct {
//		Low, High int
//	}
//	schema := validate.Struct[Bounds]({
//		"Low": validate.Int().LtField("High"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) LtField(field string) IntSchema[N] {
	number.base = number.relate(relLt, field)

	return number
}

// LteField requires a value less than or equal to the sibling field.
//
// Example:
//
//	type Bounds struct {
//		Low, High int
//	}
//	schema := validate.Struct[Bounds]({
//		"Low": validate.Int().LteField("High"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number IntSchema[N]) LteField(field string) IntSchema[N] {
	number.base = number.relate(relLte, field)

	return number
}

// GtField requires a value greater than the sibling field of the same type.
//
// Example:
//
//	type Bounds struct {
//		Low, High uint
//	}
//	schema := validate.Struct[Bounds]({
//		"High": validate.Uint().GtField("Low"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) GtField(field string) UintSchema[N] {
	number.base = number.relate(relGt, field)

	return number
}

// GteField requires a value greater than or equal to the sibling field.
//
// Example:
//
//	type Bounds struct {
//		Low, High uint
//	}
//	schema := validate.Struct[Bounds]({
//		"High": validate.Uint().GteField("Low"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) GteField(field string) UintSchema[N] {
	number.base = number.relate(relGte, field)

	return number
}

// LtField requires a value less than the sibling field.
//
// Example:
//
//	type Bounds struct {
//		Low, High uint
//	}
//	schema := validate.Struct[Bounds]({
//		"Low": validate.Uint().LtField("High"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) LtField(field string) UintSchema[N] {
	number.base = number.relate(relLt, field)

	return number
}

// LteField requires a value less than or equal to the sibling field.
//
// Example:
//
//	type Bounds struct {
//		Low, High uint
//	}
//	schema := validate.Struct[Bounds]({
//		"Low": validate.Uint().LteField("High"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number UintSchema[N]) LteField(field string) UintSchema[N] {
	number.base = number.relate(relLte, field)

	return number
}

// GtField requires a value greater than the sibling field of the same type.
//
// Example:
//
//	type Bounds struct {
//		Low, High float64
//	}
//	schema := validate.Struct[Bounds]({
//		"High": validate.Float().GtField("Low"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) GtField(field string) FloatSchema[N] {
	number.base = number.relate(relGt, field)

	return number
}

// GteField requires a value greater than or equal to the sibling field.
//
// Example:
//
//	type Bounds struct {
//		Low, High float64
//	}
//	schema := validate.Struct[Bounds]({
//		"High": validate.Float().GteField("Low"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) GteField(field string) FloatSchema[N] {
	number.base = number.relate(relGte, field)

	return number
}

// LtField requires a value less than the sibling field.
//
// Example:
//
//	type Bounds struct {
//		Low, High float64
//	}
//	schema := validate.Struct[Bounds]({
//		"Low": validate.Float().LtField("High"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) LtField(field string) FloatSchema[N] {
	number.base = number.relate(relLt, field)

	return number
}

// LteField requires a value less than or equal to the sibling field.
//
// Example:
//
//	type Bounds struct {
//		Low, High float64
//	}
//	schema := validate.Struct[Bounds]({
//		"Low": validate.Float().LteField("High"),
//	})
//	if _, err := schema.JSONSchema(); err != nil {
//		panic(err)
//	}
func (number FloatSchema[N]) LteField(field string) FloatSchema[N] {
	number.base = number.relate(relLte, field)

	return number
}
