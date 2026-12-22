package validate_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"arkoren.dev/foundation/validate"
)

// everything exposes every supported schema role to the builder coverage
// tests. Gate provides a sibling observation for conditional rules.
type everything struct {
	// Gate supplies a sibling observation for conditional validation.
	Gate string
	// Str provides the string-valued target for builder method coverage.
	Str string
	// Int provides the signed-integer target for builder method coverage.
	Int int
	// Uint provides the unsigned-integer target for builder method coverage.
	Uint uint
	// Float provides the floating-point target for builder method coverage.
	Float float64
	// Flag provides the boolean target for acceptance or presence checks.
	Flag bool
	// When provides the instant used by time-schema builder checks.
	When time.Time
	// List provides the slice-valued target for builder method coverage.
	List []string
	// Dict provides the map-valued target for builder method coverage.
	Dict map[string]string
	// Ptr distinguishes an absent pointer from a present zero pointee.
	Ptr *string
	// Obj provides the nested object target for builder method coverage.
	Obj address
}

// TestEveryBuilderSupportsTheSharedMethods verifies the shared builder
// methods configure every concrete draft and bind against the object.
func TestEveryBuilderSupportsTheSharedMethods(t *testing.T) {
	t.Parallel()

	on := validate.Eq("Gate", "on")

	pass := func(context.Context, string) error {
		return nil
	}

	schema := validate.Struct[everything]({
		"Gate": validate.String(),
		"Str":  validate.String().Bail().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).EqField("Gate").NeField("Gate").Check(pass).When(on, validate.String()),
		"Int": validate.Int().Bail().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).EqField("Int").NeField("Int").GtField("Int").GteField("Int").LtField("Int").LteField("Int").Check(func(context.Context, int) error {
			return nil
		}).When(on, validate.Int()).NotOneOf(99),
		"Uint": validate.Uint().Bail().Required().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).EqField("Uint").NeField("Uint").GtField("Uint").GteField("Uint").LtField("Uint").LteField("Uint").Check(func(context.Context, uint) error {
			return nil
		}).When(on, validate.Uint()).NotOneOf(99),
		"Float": validate.Float().Bail().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).EqField("Float").NeField("Float").GtField("Float").GteField("Float").LtField("Float").LteField("Float").Check(func(context.Context, float64) error {
			return nil
		}).When(on, validate.Float()).NotOneOf(99),
		"Flag": validate.Bool().Bail().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).EqField("Flag").NeField("Flag").Check(func(context.Context, bool) error {
			return nil
		}).When(on, validate.Bool()),
		"When": validate.Time().Bail().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).EqField("When").NeField("When").AfterField("When").BeforeField("When").Check(func(context.Context, time.Time) error {
			return nil
		}).When(on, validate.Time()),
		"List": validate.Slice(validate.String()).Bail().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).Check(func(context.Context, []string) error {
			return nil
		}).When(on, validate.Slice(validate.String())),
		"Dict": validate.Map(validate.String(), validate.String()).Bail().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).Check(func(context.Context, map[string]string) error {
			return nil
		}).When(on, validate.Map(validate.String(), validate.String())),
		"Ptr": validate.Ptr(validate.String()).Bail().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).Check(func(context.Context, *string) error {
			return nil
		}).When(on, validate.Ptr(validate.String())),
		"Obj": validate.Struct[address](nil).Bail().RequiredIf(on).RequiredUnless(on).RequiredWith("Gate").RequiredWithAll("Gate").RequiredWithout("Gate").ProhibitedIf(on).ProhibitedUnless(on).ExcludeIf(on).Check(func(context.Context, address) error {
			return nil
		}).When(on, validate.Struct[address](nil)),
	})

	if _, err := schema.Parse(context.Background(), everything{}); err != nil {
		if _, ok := errors.AsType[validate.Errors](err); !ok {
			t.Fatal(err)
		}
	}
}

// TestBuildersAreImmutable verifies deriving two schemas from one parent
// leaves the parent and the siblings unchanged, for every builder type.
func TestBuildersAreImmutable(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fail := func(code string) error {
		return validate.Fail(code, nil)
	}

	check := func(t *testing.T, name string, parent, a, b func() error) {
		t.Helper()

		for want, fn := range map[string]func() error{"p": parent, "a,p": a, "b,p": b} {
			var got []string

			for _, codes := range codesOf(t, fn()) {
				got = append(got, codes...)
			}

			slices.Sort(got)

			if strings.Join(got, ",") != want {
				t.Errorf("%s: codes = %v, want %s", name, got, want)
			}
		}
	}

	// A parent built with spare capacity must not be aliased.
	str := validate.String().Required().Check(func(context.Context, string) error {
		return fail("p")
	})
	strA := str.Check(func(context.Context, string) error {
		return fail("a")
	})
	strB := str.Check(func(context.Context, string) error {
		return fail("b")
	})

	check(t, "string",
		func() error {
			return str.Validate(ctx, "v")
		},
		func() error {
			return strA.Validate(ctx, "v")
		},
		func() error {
			return strB.Validate(ctx, "v")
		})

	in := validate.Int().Check(func(context.Context, int) error {
		return fail("p")
	})
	inA := in.Check(func(context.Context, int) error {
		return fail("a")
	})
	inB := in.Check(func(context.Context, int) error {
		return fail("b")
	})

	check(t, "int",
		func() error {
			return in.Validate(ctx, 1)
		},
		func() error {
			return inA.Validate(ctx, 1)
		},
		func() error {
			return inB.Validate(ctx, 1)
		})

	un := validate.Uint().Check(func(context.Context, uint) error {
		return fail("p")
	})
	unA := un.Check(func(context.Context, uint) error {
		return fail("a")
	})
	unB := un.Check(func(context.Context, uint) error {
		return fail("b")
	})

	check(t, "uint",
		func() error {
			return un.Validate(ctx, 1)
		},
		func() error {
			return unA.Validate(ctx, 1)
		},
		func() error {
			return unB.Validate(ctx, 1)
		})

	fl := validate.Float().Check(func(context.Context, float64) error {
		return fail("p")
	})
	flA := fl.Check(func(context.Context, float64) error {
		return fail("a")
	})
	flB := fl.Check(func(context.Context, float64) error {
		return fail("b")
	})

	check(t, "float",
		func() error {
			return fl.Validate(ctx, 1)
		},
		func() error {
			return flA.Validate(ctx, 1)
		},
		func() error {
			return flB.Validate(ctx, 1)
		})

	bo := validate.Bool().Check(func(context.Context, bool) error {
		return fail("p")
	})
	boA := bo.Check(func(context.Context, bool) error {
		return fail("a")
	})
	boB := bo.Check(func(context.Context, bool) error {
		return fail("b")
	})

	check(t, "bool",
		func() error {
			return bo.Validate(ctx, true)
		},
		func() error {
			return boA.Validate(ctx, true)
		},
		func() error {
			return boB.Validate(ctx, true)
		})

	now := time.Now()

	ti := validate.Time().Check(func(context.Context, time.Time) error {
		return fail("p")
	})
	tiA := ti.Check(func(context.Context, time.Time) error {
		return fail("a")
	})
	tiB := ti.Check(func(context.Context, time.Time) error {
		return fail("b")
	})

	check(t, "time",
		func() error {
			return ti.Validate(ctx, now)
		},
		func() error {
			return tiA.Validate(ctx, now)
		},
		func() error {
			return tiB.Validate(ctx, now)
		})

	sl := validate.Slice(validate.String()).Check(func(context.Context, []string) error {
		return fail("p")
	})
	slA := sl.Check(func(context.Context, []string) error {
		return fail("a")
	})
	slB := sl.Check(func(context.Context, []string) error {
		return fail("b")
	})

	list := []string{"x"}

	check(t, "slice",
		func() error {
			return sl.Validate(ctx, list)
		},
		func() error {
			return slA.Validate(ctx, list)
		},
		func() error {
			return slB.Validate(ctx, list)
		})

	mp := validate.Map(validate.String(), validate.String()).Check(func(context.Context, map[string]string) error {
		return fail("p")
	})
	mpA := mp.Check(func(context.Context, map[string]string) error {
		return fail("a")
	})
	mpB := mp.Check(func(context.Context, map[string]string) error {
		return fail("b")
	})

	dict := map[string]string{"k": "v"}

	check(t, "map",
		func() error {
			return mp.Validate(ctx, dict)
		},
		func() error {
			return mpA.Validate(ctx, dict)
		},
		func() error {
			return mpB.Validate(ctx, dict)
		})

	text := "v"

	pt := validate.Ptr(validate.String()).Check(func(context.Context, *string) error {
		return fail("p")
	})
	ptA := pt.Check(func(context.Context, *string) error {
		return fail("a")
	})
	ptB := pt.Check(func(context.Context, *string) error {
		return fail("b")
	})

	check(t, "ptr",
		func() error {
			return pt.Validate(ctx, &text)
		},
		func() error {
			return ptA.Validate(ctx, &text)
		},
		func() error {
			return ptB.Validate(ctx, &text)
		})

	ob := validate.Struct[derivedObject]({
		"Gate": validate.String(),
		"Val":  validate.String(),
	}).Check(func(context.Context, derivedObject) error {
		return fail("p")
	})
	obA := ob.Check(func(context.Context, derivedObject) error {
		return fail("a")
	})
	obB := ob.Check(func(context.Context, derivedObject) error {
		return fail("b")
	})

	value := derivedObject{
		Gate: "g",
	}

	check(t, "object",
		func() error {
			return ob.Validate(ctx, value)
		},
		func() error {
			return obA.Validate(ctx, value)
		},
		func() error {
			return obB.Validate(ctx, value)
		})

}

// TestForksNeverShareStorage derives many siblings from parents whose
// operation lists have been built up incrementally, so that any append that
// reused spare capacity would let one fork overwrite another. Every fork must
// keep exactly its own rule, and the parent must keep none of them.
func TestForksNeverShareStorage(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fail := func(code string) func(context.Context, string) error {
		return func(context.Context, string) error {
			return validate.Fail(code, nil)
		}
	}

	parent := validate.String().Trim().Min(1).Max(10)
	forks := make([]validate.StringSchema[string], 0, 8)

	for index := range 8 {
		forks = append(forks, parent.Check(fail(strconv.Itoa(index))))
	}

	requireCode(t, parent.Validate(ctx, "ok"), "")

	for index, fork := range forks {
		requireCode(t, fork.Validate(ctx, "ok"), strconv.Itoa(index))
	}

	intParent := validate.Int().Abs().Min(1).Max(10)
	intForks := make([]validate.IntSchema[int], 0, 8)

	for index := range 8 {
		intForks = append(intForks, intParent.Check(func(context.Context, int) error {
			return validate.Fail(strconv.Itoa(index), nil)
		}))
	}

	requireCode(t, intParent.Validate(ctx, 5), "")

	for index, fork := range intForks {
		requireCode(t, fork.Validate(ctx, 5), strconv.Itoa(index))
	}

	sliceParent := validate.Slice(validate.String()).Min(1).Max(10)
	sliceForks := make([]validate.SliceSchema[string], 0, 8)

	for index := range 8 {
		sliceForks = append(sliceForks, sliceParent.Check(func(context.Context, []string) error {
			return validate.Fail(strconv.Itoa(index), nil)
		}))
	}

	requireCode(t, sliceParent.Validate(ctx, []string{"a"}), "")

	for index, fork := range sliceForks {
		requireCode(t, fork.Validate(ctx, []string{"a"}), strconv.Itoa(index))
	}

	mapParent := validate.Map(validate.String(), validate.Int()).Min(1).Max(10)
	mapForks := make([]validate.MapSchema[string, int], 0, 8)

	for index := range 8 {
		mapForks = append(mapForks, mapParent.Check(func(context.Context, map[string]int) error {
			return validate.Fail(strconv.Itoa(index), nil)
		}))
	}

	requireCode(t, mapParent.Validate(ctx, map[string]int{"a": 1}), "")

	for index, fork := range mapForks {
		requireCode(t, fork.Validate(ctx, map[string]int{"a": 1}), strconv.Itoa(index))
	}

	pointerParent := validate.Ptr(validate.String().Min(1)).Bail()
	pointerForks := make([]validate.PtrSchema[string], 0, 8)
	text := "ok"

	for index := range 8 {
		pointerForks = append(pointerForks, pointerParent.Check(func(context.Context, *string) error {
			return validate.Fail(strconv.Itoa(index), nil)
		}))
	}

	requireCode(t, pointerParent.Validate(ctx, &text), "")

	for index, fork := range pointerForks {
		requireCode(t, fork.Validate(ctx, &text), strconv.Itoa(index))
	}

	present := address{
		Street: "Main",
	}
	structParent := validate.Struct[address]({
		"Street": validate.String(),
	}).Bail()
	structForks := make([]validate.StructSchema[address], 0, 8)

	for index := range 8 {
		structForks = append(structForks, structParent.Check(func(context.Context, address) error {
			return validate.Fail(strconv.Itoa(index), nil)
		}))
	}

	requireCode(t, structParent.Validate(ctx, present), "")

	for index, fork := range structForks {
		requireCode(t, fork.Validate(ctx, present), strconv.Itoa(index))
	}
}

// TestForksNormalizeIndependently checks that normalizers recorded after a
// fork point stay with their own fork, since normalizers live in a separate
// slice from the rules.
func TestForksNormalizeIndependently(t *testing.T) {
	t.Parallel()

	parent := validate.String().Trim()
	upper := parent.ToUpper()
	lower := parent.ToLower()

	for _, tc := range []struct {
		name   string
		schema validate.StringSchema[string]
		want   string
	}{
		{
			"parent",
			parent,
			"Ada",
		},
		{
			"upper",
			upper,
			"ADA",
		},
		{
			"lower",
			lower,
			"ada",
		},
	} {
		got, err := tc.schema.Parse(context.Background(), " Ada ")

		if err != nil || got != tc.want {
			t.Errorf("%s: Parse = %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
}

// TestCallerContainersAreCopiedOnInput changes every container a caller hands
// to a schema after construction and checks the schema keeps its own copy.
func TestCallerContainersAreCopiedOnInput(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	allowed := []string{"a", "b"}
	text := validate.String().OneOf(allowed...)
	allowed[0] = "z"

	requireCode(t, text.Validate(ctx, "a"), "")
	requireCode(t, text.Validate(ctx, "z"), "one_of")

	numbers := []int{1, 2}
	number := validate.Int().OneOf(numbers...)
	numbers[0] = 9

	requireCode(t, number.Validate(ctx, 1), "")
	requireCode(t, number.Validate(ctx, 9), "one_of")

	defaults := []string{"x"}
	list := validate.Slice(validate.String()).Default(defaults)
	defaults[0] = "changed"

	got, err := list.Parse(ctx, nil)

	if err != nil || len(got) != 1 || got[0] != "x" {
		t.Fatalf("slice default = %v, %v", got, err)
	}

	entries := map[string]int{"k": 1}
	dict := validate.Map(validate.String(), validate.Int()).Default(entries)
	entries["k"] = 2

	parsed, err := dict.Parse(ctx, nil)

	if err != nil || parsed["k"] != 1 {
		t.Fatalf("map default = %v, %v", parsed, err)
	}
}

// TestForksConcurrentUse derives and runs forks of one parent from many
// goroutines. Under the race detector it fails when any fork writes memory
// that another fork or the parent reads.
func TestForksConcurrentUse(t *testing.T) {
	t.Parallel()

	parent := validate.String().Trim().Min(1)
	list := validate.Slice(validate.String().Trim()).Min(1)
	group := sync.WaitGroup{}

	for worker := range 16 {
		group.Add(1)

		go func() {
			defer group.Done()

			code := strconv.Itoa(worker)

			for range 100 {
				fork := parent.Max(worker + 1).Check(func(context.Context, string) error {
					return validate.Fail(code, nil)
				})
				items := list.Max(worker + 1).Check(func(context.Context, []string) error {
					return validate.Fail(code, nil)
				})

				if got := codesOf(t, fork.Validate(context.Background(), "a"))[""]; len(got) != 1 || got[0] != code {
					t.Errorf("worker %d: fork codes = %v", worker, got)

					return
				}

				if got := codesOf(t, items.Validate(context.Background(), []string{"a"}))[""]; len(got) != 1 || got[0] != code {
					t.Errorf("worker %d: slice codes = %v", worker, got)

					return
				}

				if err := parent.Validate(context.Background(), "a"); err != nil {
					t.Errorf("worker %d: parent changed: %v", worker, err)

					return
				}
			}
		}()
	}

	group.Wait()
}
