package application

import (
	"log/slog"
	"runtime/debug"
	"time"

	"arkoren.dev/core/application/internal/health"
	"arkoren.dev/core/application/internal/lifecycle"
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// State identifies the application lifecycle phase.
//
// State values are stable lowercase strings suitable for diagnostics and JSON.
// Empty input retains the meaning of StateNew when formatted with String.
//
// Example: _ = application.State("running") == application.StateRunning
type State string

// Environment names a deployment for configuration and diagnostic output.
// New resolves the empty value to Development; custom nonempty names are kept
// unchanged and use the JSON default log handler, like Staging and Production.
// Environment matching during composition is exact and case-sensitive.
//
//	app := application.New({
//		Environment: application.Production,
//	})
//	fmt.Println(app.Environment())
type Environment string

const (
	// Development identifies local development. It is the default.
	// It selects the text log handler but does not enable debug logging.
	//
	// Example: app := application.New(); _ = app.Environment() == application.Development
	Development Environment = "development"

	// Staging identifies a pre-production deployment.
	// Like other nondevelopment environments, it selects JSON logging.
	//
	//
	//	app := application.New({
	//		Environment: application.Staging,
	//	})
	//	fmt.Println(app.Environment())
	Staging Environment = "staging"

	// Production identifies a production deployment.
	// It selects JSON logging; access controls and debug policy remain explicit.
	//
	//
	//	app := application.New({
	//		Environment: application.Production,
	//	})
	//	fmt.Println(app.Environment())
	Production Environment = "production"
)

// Application coordinates startup hooks, runners, health checks, lifecycle
// events, and shutdown. Private lifecycle and health modules synchronize their
// state without holding locks while user callbacks run. Start and Run wire
// concrete dependencies before startup. Construction configures settings only.
//
//	app := application.New()
//	if err := app.Run(ctx, func(composer *application.Composer) {
//		composer.Run(serve)
//	}); err != nil {
//		return err
//	}
type Application struct {
	// events receives lifecycle events. It is never nil.
	events *event.Bus

	// logger reports lifecycle progress and listener failures. It is never
	// nil, carries the env attribute, and is always wrapped by the telemetry
	// handler. Span contexts are correlated even before startup; export and
	// diagnostic capture require started telemetry. It never changes after New.
	logger *slog.Logger

	// bareLogger is logger without the telemetry handler. Telemetry
	// drivers receive it so their own failures are never exported again.
	bareLogger *slog.Logger

	// telemetry is the stable, non-nil telemetry handle. It remains a no-op
	// unless a driver is configured or Composer.MCPTools attaches capture.
	telemetry *telemetry.Telemetry

	// telemetryConfigured reports whether the application starts and shuts
	// telemetry down: a driver was configured, or Composer.MCPTools requested
	// capture. Composition finishes before this setting is used for startup.
	telemetryConfigured bool

	// setup is the Setup handed to the telemetry driver on Start.
	setup telemetry.Setup

	// level is the minimum level shared by the default handler and any
	// handler built by Options.LogHandler.
	level slog.LevelVar

	// environment is the deployment environment.
	environment Environment

	// debug reports whether debug logging was requested at construction.
	debug bool

	// shutdownTimeout bounds the shutdown performed by Run.
	shutdownTimeout time.Duration

	// health owns registered checks and their latest background results.
	health *health.Monitor

	// healthDetails reports whether the verbose readiness probe shows check
	// errors.
	healthDetails bool

	// name is the service name.
	name string

	// version is the service version.
	version string

	// build describes the running binary, read once by New.
	build BuildInfo

	// execution owns lifecycle state and synchronous composition permissions.
	execution *lifecycle.Runtime
}

const (
	// StateNew identifies an application that has not started.
	//
	// Example: _ = application.New().State() == application.StateNew
	StateNew State = "new"

	// StateStarting identifies an application composing dependencies or
	// executing startup callbacks.
	//
	// Example: _ = application.StateStarting.String() // "starting"
	StateStarting State = "starting"

	// StateRunning identifies an application whose runners are live.
	//
	// Example: _ = application.StateRunning.String() // "running"
	StateRunning State = "running"

	// StateStopping identifies an application draining runners, releasing
	// acquired resources, and finalizing telemetry.
	//
	// Example: _ = application.StateStopping.String() // "stopping"
	StateStopping State = "stopping"

	// StateStopped identifies an application whose cleanup and telemetry
	// finalization have finished.
	//
	// Example: _ = application.StateStopped.String() // "stopped"
	StateStopped State = "stopped"

	// StateFailed identifies an application whose startup failed and was
	// rolled back.
	//
	// Example: _ = application.StateFailed.String() // "failed"
	StateFailed State = "failed"
)

// String returns the state's wire value unchanged. An empty State denotes a
// new application for compatibility with the original zero-value state.
// Unknown nonempty values are preserved for diagnostics.
//
// Example: _ = application.StateRunning.String() // "running"
func (state State) String() string {
	if state == "" {
		return "new"
	}

	return string(state)
}

// New creates an application in [StateNew] from option literals; see [Options]
// for every setting and its default. When several literals are given, each
// non-zero field of a later one replaces the earlier value, and with none the
// application uses the defaults. New does no lifecycle I/O; the configured
// LogHandler factory runs once. Telemetry and the handler factory stay shared
// with the caller, and editing a literal afterwards changes nothing.
//
//	app := application.New({
//		Name:        "billing",
//		Environment: application.Production,
//	})
func New(layers ...Options) *Application {
	config := complete(layers)

	application := &Application{
		shutdownTimeout: config.ShutdownTimeout,

		healthDetails: config.HealthDetails,
		name:          config.Name,
		version:       config.Version,
		build:         newBuildInfo(debug.ReadBuildInfo()),
		environment:   config.Environment,
		debug:         config.Debug,
	}

	application.level.Set(slog.LevelInfo)

	if application.debug {
		application.level.Set(slog.LevelDebug)
	}

	build := config.LogHandler

	if build == nil {
		build = func(level slog.Leveler) slog.Handler {
			return newDefaultHandler(application.environment, level)
		}
	}

	handler := build(&application.level)

	application.telemetryConfigured = config.Telemetry != nil
	application.telemetry = config.Telemetry

	if !application.telemetryConfigured {
		application.telemetry = telemetry.New(nil)
	}

	// The logger is always wrapped, even without telemetry: the wrapper only
	// exports or feeds observers while telemetry is started, so a logger taken
	// before [Composer.MCPTools] still reaches diagnostic capture.
	application.bareLogger = tagLogger(slog.New(handler), config)
	application.logger = tagLogger(slog.New(application.telemetry.Handler(handler)), config)
	application.setup = telemetry.Setup{
		Resource: telemetry.Resource{
			Service:     config.Name,
			Version:     config.Version,
			Environment: string(config.Environment),
		},
		Logger: application.bareLogger,
	}

	application.events = event.New({
		Logger: application.logger,
	})

	application.health = health.New(config.ReadinessInterval, config.ReadinessTimeout, application.healthTransitions)
	application.execution = lifecycle.New(application.logger, config.ShutdownTimeout,
		application.lifecycleSignal, application.startTelemetry, application.shutdownTelemetry,
		application.health.Runner, application.health.Reset)

	return application
}

// tagLogger adds the env, service, and version attributes to logger. Service
// and version are added only when set.
func tagLogger(logger *slog.Logger, config Options) *slog.Logger {
	logger = logger.With("env", string(config.Environment))

	if config.Name != "" {
		logger = logger.With("service", config.Name)
	}

	if config.Version != "" {
		logger = logger.With("version", config.Version)
	}

	return logger
}

// Logger returns the stable application logger, tagged with env and configured
// service/version attributes. A valid span context adds trace_id and span_id
// to local output even before startup or without application telemetry.
// Export and diagnostic capture begin only when telemetry starts. A logger
// obtained before Composer.MCPTools still reaches capture attached later.
// Pass this handle to services instead of the application.
//
//	app := application.New()
//	app.Logger().InfoContext(ctx, "billing configured")
func (application *Application) Logger() *slog.Logger {
	return application.logger
}

// Telemetry returns the stable, non-nil application telemetry handle. Without
// Options.Telemetry or Composer.MCPTools it records nothing. Diagnostic capture
// enables local recording without requiring a primary export driver; recording
// starts after composition. The application owns the handle's lifecycle.
// This is not the process default unless SetDefaults publishes it.
//
//	handle := app.Telemetry()
//	ctx, span := handle.Tracer("example.com/billing").Start(ctx, "billing charge")
//	defer span.End()
func (application *Application) Telemetry() *telemetry.Telemetry {
	return application.telemetry
}

// SetDefaults publishes the application's logger and telemetry as the
// process-wide defaults with [slog.SetDefault] and [telemetry.SetDefault], so
// code that logs or traces without being handed them is correlated and
// exported. It is a method, not an option, so the global mutation is visible
// at the call site. It publishes the same handles, so diagnostic capture attached
// later during composition also reaches callers using the process defaults.
// Without a driver or diagnostic capture, the published telemetry records nothing.
//
//	app := application.New()
//	app.SetDefaults()
//	slog.InfoContext(ctx, "using application defaults")
func (application *Application) SetDefaults() {
	slog.SetDefault(application.logger)
	telemetry.SetDefault(application.telemetry)
}

// Environment returns the construction-time deployment name. Empty configuration
// has already resolved to Development; custom nonempty names are unchanged.
//
// Example: app := application.New(); fmt.Println(app.Environment())
func (application *Application) Environment() Environment {
	return application.environment
}

// Debug reports the construction-time debug flag, independently of environment
// and changes made through SetLogLevel. Compose debug-only wiring
// with a plain if: if composer.App().Debug() { ... }.
//
// Example: app := application.New(); fmt.Println(app.Debug()) // false
func (application *Application) Debug() bool {
	return application.debug
}

// SetLogLevel changes the minimum log level at runtime. It affects
// every handler built on the application's level variable, without changing
// Debug or any construction-time decision already made from it.
//
// Example: app := application.New(); app.SetLogLevel(slog.LevelWarn)
func (application *Application) SetLogLevel(level slog.Level) {
	application.level.Set(level)
}

// Events returns the bus that receives the lifecycle topics [Starting],
// [Started], [Stopping], [Stopped], and [Failed], and the readiness topics
// [Ready], [Unready], [CheckFailed], and [CheckRecovered]. Pass it to the Events
// option of Arkoren packages so they publish their topics on it, and to
// application code that listens or dispatches its own topics, instead of
// passing the application. Only the application dispatches the lifecycle
// and readiness topics.
//
//	consumer := queue.NewConsumer(driver, {
//		Events: app.Events(),
//	})
func (application *Application) Events() *event.Bus {
	return application.events
}

// State returns the current lifecycle phase under the application's state lock.
// StateStopped is published only after cleanup and telemetry finalization.
//
// Example: app := application.New(); fmt.Println(app.State()) // new
func (application *Application) State() State {
	state, _ := application.execution.Snapshot()

	return State(state)
}

// Live reports whether the application is running, no runner has failed,
// and the runner group has not finished. It does not run health checks or
// inspect their cached verdict; use ReadyHandler for traffic readiness.
//
// Example: app := application.New(); fmt.Println(app.Live()) // false
func (application *Application) Live() bool {
	return application.execution.Live()
}
