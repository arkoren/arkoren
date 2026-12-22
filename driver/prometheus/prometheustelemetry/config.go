package prometheustelemetry

import (
	"cmp"
	"errors"
	"reflect"

	"arkoren.dev/core/options"

	"github.com/prometheus/client_golang/prometheus"
)

// defaultMaxSeries bounds retained label combinations for each instrument.
// Dropping new combinations preserves existing cumulative values under a flood.
const defaultMaxSeries = 1000

// defaultMaxInstruments bounds instrument definitions retained by one driver.
// Otherwise dynamically chosen names or keys could bypass the per-series cap.
const defaultMaxInstruments = 1000

// Options configures [New]: a [Driver]'s registry, optional built-in
// collectors, and retained-state bounds. Every field is optional and its zero
// value selects the default documented on the field. When [New] receives several
// literals, each non-zero field of a later one replaces the earlier value (see
// [options.Merge]), so a later literal cannot turn a Disable field back off.
// Registerer and Gatherer remain caller-owned and may contain native collectors.
//
// Example:
//
//	driver := prometheustelemetry.New({
//		Namespace:             "shop",
//		DisableRuntimeMetrics: true,
//	})
//	service := telemetry.New(driver)
//	_ = service
type Options struct {
	// Registerer receives the collectors of the driver. Nil uses Gatherer
	// when it also implements [prometheus.Registerer], as a
	// [*prometheus.Registry] does; otherwise a registry the driver creates,
	// which is also the default Gatherer. Setting only Registerer to a
	// [*prometheus.Registry] also serves it, as that registry is its own
	// Gatherer. A nil pointer is an invalid native handle: Start returns an
	// error and [Driver.Handler] answers 503.
	//
	// Example:
	//
	//	options := prometheustelemetry.Options{
	//		Registerer: prometheus.NewRegistry(),
	//	}
	//	_ = options
	Registerer prometheus.Registerer

	// Gatherer is what [Driver.Handler] serves. Nil uses Registerer when it
	// also implements [prometheus.Gatherer], as a [*prometheus.Registry]
	// does; otherwise the handler answers 501 Not Implemented. A typed-nil
	// pointer is invalid and the handler answers a fixed 503 instead.
	//
	// Example:
	//
	//	options := prometheustelemetry.Options{
	//		Gatherer: prometheus.NewRegistry(),
	//	}
	//	_ = options
	Gatherer prometheus.Gatherer

	// Namespace prefixes every instrument name, as in namespace_name. Empty,
	// the default, adds no prefix. Runtime metrics and target_info keep their
	// names.
	//
	// Example:
	//
	//	options := prometheustelemetry.Options{
	//		Namespace: "shop",
	//	}
	//	_ = options
	Namespace string

	// DisableRuntimeMetrics stops Start from registering the Go and process
	// collectors, which are otherwise registered on Start and unregistered on
	// Stop. A collector the registry already holds is left alone.
	//
	// Example:
	//
	//	options := prometheustelemetry.Options{
	//		DisableRuntimeMetrics: true,
	//	}
	//	_ = options
	DisableRuntimeMetrics bool

	// DisableTargetInfo stops the driver from exposing the resource as a
	// target_info gauge, which the OpenTelemetry to Prometheus compatibility
	// specification asks for and the driver otherwise registers. Resource
	// attributes are never added to other series either way.
	//
	// Example:
	//
	//	options := prometheustelemetry.Options{
	//		DisableTargetInfo: true,
	//	}
	//	_ = options
	DisableTargetInfo bool

	// MaxSeries bounds distinct label combinations retained per instrument,
	// including the unlabeled combination. New combinations beyond the limit
	// are dropped without creating Prometheus children or exemplars; admitted
	// combinations continue recording without eviction or counter resets.
	// Zero selects the finite default of 1000; -1, like any negative value,
	// records no metrics. Neither selects unlimited retention.
	//
	// Example:
	//
	//	options := prometheustelemetry.Options{
	//		MaxSeries: 200,
	//	}
	//	_ = options
	MaxSeries int

	// MaxInstruments bounds distinct instrument definitions per driver, so
	// variable names and label keys cannot bypass MaxSeries. [Driver.Instrument]
	// returns an error for a new definition beyond the limit; repeated definitions
	// still return their original recorder. Zero selects the finite default of
	// 1000; -1, like any negative value, admits no instruments. Native
	// collectors are not counted. This bounds driver state, not the telemetry
	// facade's definition cache; instrument names and keys must remain trusted,
	// fixed declarations.
	//
	// Example:
	//
	//	options := prometheustelemetry.Options{
	//		MaxInstruments: 100,
	//	}
	//	_ = options
	MaxInstruments int
}

// newConfig merges the literals and replaces zero limits by the finite
// defaults of 1000 instrument definitions and 1000 label combinations per
// instrument. Negative limits are kept: they disable admission and never remove
// the bound.
func newConfig(layers ...Options) Options {
	settings := options.Merge(layers)
	settings.MaxSeries = cmp.Or(settings.MaxSeries, defaultMaxSeries)
	settings.MaxInstruments = cmp.Or(settings.MaxInstruments, defaultMaxInstruments)

	return settings
}

// resolved fills the registry defaults described on [Options.Registerer] and
// [Options.Gatherer].
func (settings Options) resolved() Options {
	if settings.Registerer == nil {
		settings.Registerer, _ = settings.Gatherer.(prometheus.Registerer)
	}

	if settings.Registerer == nil {
		registry := prometheus.NewRegistry()
		settings.Registerer = registry

		if settings.Gatherer == nil {
			settings.Gatherer = registry
		}
	}

	if settings.Gatherer == nil {
		settings.Gatherer, _ = settings.Registerer.(prometheus.Gatherer)
	}

	return settings
}

// validate rejects typed-nil native pointers without replacing borrowed handles
// or changing nil-interface default resolution. Native method panics from other
// invalid custom implementations remain the caller's responsibility.
func (settings Options) validate() error {
	for _, handle := range []any{settings.Registerer, settings.Gatherer} {
		if handle == nil {
			continue
		}

		value := reflect.ValueOf(handle)

		if value.Kind() == reflect.Pointer && value.IsNil() {
			return errors.New("prometheus telemetry: typed-nil registry handle")
		}
	}

	return nil
}
