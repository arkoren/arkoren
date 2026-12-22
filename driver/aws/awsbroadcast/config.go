package awsbroadcast

import "log/slog"

// SQSOptions configures [NewSQS] and [NewSQSFrom]. Every field is optional at
// the type level and its zero value selects the default documented on the field,
// but construction still requires routing: at least one Queues entry or a
// QueueURL. When a constructor receives several literals, each non-zero field of
// a later one replaces the earlier value, the Queues map whole (see
// [options.Merge]). A field cannot be reset to its zero value by a later layer.
//
// SNS has required routing only, so [NewSNS] and [NewSNSFrom] take no options.
//
// Example:
//
//	driver, err := awsbroadcast.NewSQS(ctx, {
//		QueueURL: "https://sqs.eu-west-1.amazonaws.com/123456789012/events",
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
type SQSOptions struct {
	// Queues maps broadcast names to SQS queue URLs for publishing. Names must
	// be valid broadcast names and URLs nonblank. The map is copied at input and
	// again at publication. The default, empty, publishes nowhere.
	//
	// Example:
	//
	//	record := awsbroadcast.SQSOptions{
	//		Queues: {
	//			"users.created": "https://sqs.eu-west-1.amazonaws.com/123456789012/users",
	//		},
	//	}
	//	_ = record.Queues
	Queues map[string]string

	// QueueURL binds a consumer to one queue. The default, empty, is valid only
	// when Queues is not empty.
	//
	// Example:
	//
	//	record := awsbroadcast.SQSOptions{
	//		QueueURL: "https://sqs.eu-west-1.amazonaws.com/123456789012/events",
	//	}
	//	_ = record.QueueURL
	QueueURL string

	// WaitTimeSeconds controls long polling. The default, zero, uses 20
	// seconds; construction rejects other values outside 1 through 20.
	//
	// Example:
	//
	//	record := awsbroadcast.SQSOptions{
	//		WaitTimeSeconds: 5,
	//	}
	//	_ = record.WaitTimeSeconds
	WaitTimeSeconds int32

	// MaxMessages controls the receive batch size. The default, zero, uses one
	// message; construction rejects other values outside 1 through 10.
	//
	// Example:
	//
	//	record := awsbroadcast.SQSOptions{
	//		MaxMessages: 5,
	//	}
	//	_ = record.MaxMessages
	MaxMessages int32

	// Logger records dropped messages and handler failures. The default, nil,
	// selects [slog.Default] at construction. The logger is shared, not copied.
	//
	// Example:
	//
	//	record := awsbroadcast.SQSOptions{
	//		Logger: slog.New(slog.DiscardHandler),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}
