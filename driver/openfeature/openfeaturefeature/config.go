package openfeaturefeature

import (
	"maps"

	"github.com/open-feature/go-sdk/openfeature"
)

// Options configures the ambient context of the provider that [New] owns. Every
// field is optional. When New receives several literals, each non-zero field of
// a later one replaces the earlier value whole (see [options.Merge]).
// [NewFrom] takes no options: the supplied client carries its own evaluation
// context. The context is copied at construction, so later edits to the
// attribute map a caller passed cannot change the driver; nested application
// values are shared rather than cloned.
//
// Example:
//
//	driver := openfeaturefeature.New(provider, {
//		EvaluationContext: openfeature.NewTargetlessEvaluationContext(map[string]any{
//			"env": "prod",
//		}),
//	})
//	_ = driver
type Options struct {
	// EvaluationContext is the ambient context every evaluation starts from.
	// Per-evaluation subject attributes and a nonempty targeting key take
	// precedence over ambient values. The zero context, the default, adds
	// nothing.
	//
	// Example:
	//
	//	record := openfeaturefeature.Options{
	//		EvaluationContext: openfeature.NewTargetlessEvaluationContext(map[string]any{
	//			"env": "prod",
	//		}),
	//	}
	//	_ = record.EvaluationContext
	EvaluationContext openfeature.EvaluationContext
}

// cloneContext copies the owned outer attribute map, preserving targeting key
// and the identity of arbitrary application values stored in the map.
func cloneContext(evaluationContext openfeature.EvaluationContext) openfeature.EvaluationContext {
	return openfeature.NewEvaluationContext(evaluationContext.TargetingKey(), maps.Clone(evaluationContext.Attributes()))
}
