package temporal

import (
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

// Options configures [New] and [NewFrom]. Every field is optional and its zero
// value selects the default documented on the field. When a constructor
// receives several literals, each non-zero field of a later one replaces the
// earlier value (see [options.Merge]); a field cannot be reset to zero by a
// later literal. SDK option records are replaced whole and copied by value, not
// recursively. Dependencies and native SDK internals keep their ownership.
//
// Example:
//
//	host := temporal.New({
//		TaskQueue: "orders",
//	})
//	_ = host.TaskQueue()
type Options struct {
	// HostPort is the address of the Temporal frontend. Empty selects
	// [client.DefaultHostPort]. [NewFrom] ignores it.
	//
	// Example:
	//
	//	record := temporal.Options{
	//		HostPort: "localhost:7233",
	//	}
	//	_ = record.HostPort
	HostPort string

	// Namespace is the Temporal namespace. Empty selects "default". [NewFrom]
	// ignores it.
	//
	// Example:
	//
	//	record := temporal.Options{
	//		Namespace: "orders",
	//	}
	//	_ = record.Namespace
	Namespace string

	// TaskQueue is the task queue the worker polls and runs are submitted to.
	// Empty selects "arkoren".
	//
	// Example:
	//
	//	record := temporal.Options{
	//		TaskQueue: "orders",
	//	}
	//	_ = record.TaskQueue
	TaskQueue string

	// Logger supplies the logger of a client dialed by [Host.Start]. Nil adapts
	// slog.Default at startup; an explicit native ClientOptions.Logger wins.
	// [NewFrom] ignores it because SDK workers inherit the caller-owned
	// client's logger, which this host cannot replace.
	//
	// Example:
	//
	//	record := temporal.Options{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger

	// ClientOptions is the base set of client options, for TLS, credentials,
	// and interceptors. HostPort and Namespace always override the matching
	// fields, including when the defaults supply them. [NewFrom] ignores it;
	// configure the native client before wrapping it.
	//
	// Example:
	//
	//	record := temporal.Options{
	//		ClientOptions: client.Options{
	//			Identity: "orders-api",
	//		},
	//	}
	//	_ = record.ClientOptions
	ClientOptions client.Options

	// WorkerOptions is passed to [worker.New].
	//
	// Example:
	//
	//	record := temporal.Options{
	//		WorkerOptions: worker.Options{
	//			MaxConcurrentActivityExecutionSize: 10,
	//		},
	//	}
	//	_ = record.WorkerOptions
	WorkerOptions worker.Options

	// WorkerStopTimeout supplies Temporal's native graceful-stop wait. Zero
	// selects ten seconds and a negative value disables the wait. A nonzero
	// native WorkerOptions.WorkerStopTimeout wins, including a negative one.
	// The SDK can apply the wait separately to internal workers and then cancel
	// activity contexts; this is not a total shutdown deadline. Callbacks must
	// cooperate, and SDK shutdown hooks must return. [NewFrom] applies it.
	//
	// Example:
	//
	//	record := temporal.Options{
	//		WorkerStopTimeout: time.Second,
	//	}
	//	_ = record.WorkerStopTimeout
	WorkerStopTimeout time.Duration

	// DisableWorker makes [Host.Start] dial without creating a worker, even
	// when drivers registered workflows or activities. The default, false,
	// creates a worker once something is registered; a host with no
	// registrations never creates one. [Host.WorkerDisabled] reports the flag.
	// [NewFrom] applies it.
	//
	// Example:
	//
	//	record := temporal.Options{
	//		DisableWorker: true,
	//	}
	//	_ = record.DisableWorker
	DisableWorker bool
}

// defaultWorkerStopTimeout is the graceful-stop wait [Options.WorkerStopTimeout]
// selects when it is zero.
const defaultWorkerStopTimeout = 10 * time.Second
