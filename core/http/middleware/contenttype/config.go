package contenttype

import (
	"arkoren.dev/core/event"
	"arkoren.dev/foundation/problem"
)

// Options configures [Middleware]. Every field is optional. When several
// literals are passed, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]). The middleware keeps its own copy of the
// allowed list; the event bus stays shared.
//
// Example:
//
//	r := router.New()
//	r.Use(contenttype.Middleware({
//		Allowed: {
//			"application/json",
//		},
//	}))
type Options struct {
	// Allowed lists the accepted media types. An entry such as
	// "application/json" matches that exact type; an entry starting with "+",
	// such as "+json", matches every type with that structured syntax suffix.
	// Matching ignores case and media type parameters such as charset. The
	// default, an empty list, accepts application/json and "+json"; an empty
	// list can never widen what is accepted.
	Allowed []string

	// ErrorResponse is the problem returned for a rejected request. Only the
	// complete zero value uses [ErrUnsupportedMediaType]; an absent status in a
	// nonzero problem is preserved for the problem renderer to complete.
	ErrorResponse problem.Details

	// Events receives [Rejected] for every disallowed Content-Type, regardless
	// of ErrorResponse's status. The default, nil, publishes nothing.
	Events *event.Bus
}
