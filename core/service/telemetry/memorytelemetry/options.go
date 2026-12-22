package memorytelemetry

// Default recording capacities used when an [Options] field is zero.
const (
	// defaultMaxSpans is how many finished spans the ring keeps by default.
	defaultMaxSpans = 1000

	// defaultMaxLogs is how many exported log records the ring keeps by
	// default.
	defaultMaxLogs = 1000

	// defaultMaxSeries is how many label combinations each instrument keeps
	// by default.
	defaultMaxSeries = 1000
)

// Options configures [New]. Every field is optional: zero selects the default
// capacity and a negative value keeps nothing of that kind. When [New] receives
// several literals, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]).
//
// Example:
//
//	store := memorytelemetry.New({
//		MaxSpans: 500,
//		MaxLogs:  -1,
//	})
type Options struct {
	// MaxSpans is the capacity of the ring of finished spans; the oldest span
	// is dropped when it is full. Zero selects 1000. A negative value keeps no
	// spans: the driver then only generates and propagates IDs.
	MaxSpans int

	// MaxLogs is the capacity of the ring of exported log records; the oldest
	// record is dropped when it is full. Zero selects 1000. A negative value
	// keeps no logs.
	MaxLogs int

	// MaxSeries is how many distinct label combinations one instrument keeps.
	// Recordings with a new combination beyond it are dropped, never existing
	// series. Zero selects 1000. A negative value keeps no metrics.
	MaxSeries int
}
