package rabbitmqbroadcast

import (
	"log/slog"
)

// Options configures [New] and [NewFrom]. Every field is optional and its zero
// value selects the default documented on the field. The AMQP URL or borrowed
// connection is a constructor argument. When a constructor receives several
// literals, each non-zero field of a later one replaces the earlier value (see
// [options.Merge]). The logger stays shared.
//
// Example:
//
//	driver, err := rabbitmqbroadcast.New("amqp://localhost:5672/", {
//		Exchange: "billing.events",
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
type Options struct {
	// Exchange is the name of the topic exchange for events. Empty selects
	// [DefaultAMQPExchange] ("arkoren:events"). Start declares a durable topic
	// exchange, so an existing exchange must have compatible properties.
	// Replacing this name does not migrate existing bindings or subscribers.
	//
	// Example:
	//
	//	record := rabbitmqbroadcast.Options{
	//		Exchange: "billing.events",
	//	}
	//	_ = record.Exchange
	Exchange string

	// Logger records handler errors and recovered panics without attaching
	// bodies; application error and panic text can still contain sensitive
	// data. Nil selects slog.Default() at construction. These reports do not
	// change the auto-acknowledgement delivery policy.
	//
	// Example:
	//
	//	record := rabbitmqbroadcast.Options{
	//		Logger: slog.Default(),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}
