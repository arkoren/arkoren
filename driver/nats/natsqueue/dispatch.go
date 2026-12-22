package natsqueue

import (
	"context"
	"fmt"

	"arkoren.dev/core/service/queue"
	"github.com/nats-io/nats.go"
)

// Dispatch JSON-encodes message and publishes it to its configured JetStream subject.
// A non-empty message ID is sent as Nats-Msg-Id for JetStream deduplication.
// Empty IDs receive an opaque generated value. Logical queue mapping is trusted
// construction data; native acceptance does not mean worker completion.
//
// Example:
//
//	if err := driver.Dispatch(ctx, queue.Message{Name: "email", Queue: "emails", Payload: []byte(`{}`)}); err != nil {
//		return err
//	}
func (driver *Driver) Dispatch(ctx context.Context, message queue.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return driver.dispatch(ctx, message)
}

// dispatch prepares and publishes a message to its configured subject.
func (driver *Driver) dispatch(ctx context.Context, message queue.Message) error {
	jobQueue, err := driver.queue(message.Queue)

	if err != nil {
		return err
	}

	message, err = identifyMessage(message)

	if err != nil {
		return err
	}

	body, err := marshalMessage(message)

	if err != nil {
		return err
	}

	return driver.publishMessage(ctx, jobQueue.Subject, message.ID, body)
}

// publishMessage publishes a prepared message and applies its optional ID header.
func (driver *Driver) publishMessage(ctx context.Context, subject, id string, body []byte) error {
	jetStream, err := driver.started()

	if err != nil {
		return err
	}

	publication := nats.NewMsg(subject)
	publication.Data = body

	if id != "" {
		publication.Header.Set(nats.MsgIdHdr, id)
	}

	_, err = jetStream.PublishMsg(publication, nats.Context(ctx))

	if err != nil {
		return fmt.Errorf("publish JetStream job message: %w", err)
	}

	return nil
}
