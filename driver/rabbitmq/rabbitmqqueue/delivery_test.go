package rabbitmqqueue

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"

	"arkoren.dev/core/service/queue"
	"github.com/rabbitmq/amqp091-go"
)

// TestDeliveryMessageUsesAMQPMessageIDAndAttemptHeader verifies that delivery
// metadata comes from the broker.
func TestDeliveryMessageUsesAMQPMessageIDAndAttemptHeader(t *testing.T) {
	t.Parallel()

	message, err := deliveryMessage("work", amqp091.Delivery{
		Body:      []byte(`{"name":"email","queue":"untrusted","payload":"e30="}`),
		MessageId: "amqp-id",
		Headers: amqp091.Table{
			attemptHeader: int32(3),
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	assertAMQPBrokerMessage(t, message)
}

// TestDeliveryMessageAddsAttemptForBrokerRedelivery verifies redelivery attempt
// counting.
func TestDeliveryMessageAddsAttemptForBrokerRedelivery(t *testing.T) {
	t.Parallel()

	message, err := deliveryMessage("work", amqp091.Delivery{
		Body:        []byte(`{"name":"email","payload":"e30="}`),
		Redelivered: true,
	})

	if err != nil {
		t.Fatal(err)
	}

	if message.Attempts != 2 {
		t.Fatalf("attempts = %d, want 2", message.Attempts)
	}
}

// TestDeliveryMessageRejectsMalformedBody verifies invalid payload rejection.
func TestDeliveryMessageRejectsMalformedBody(t *testing.T) {
	t.Parallel()

	_, err := deliveryMessage("work", amqp091.Delivery{
		Body: []byte("not JSON"),
	})

	if !errors.Is(err, ErrInvalidDelivery) {
		t.Fatalf("error = %v, want %v", err, ErrInvalidDelivery)
	}
}

// TestPublishingCreatesPersistentInitialAttempt verifies persistent message properties.
func TestPublishingCreatesPersistentInitialAttempt(t *testing.T) {
	t.Parallel()

	published := publishing("message-1", []byte("body"), 1)

	assertPersistentAMQPPublishing(t, published)
}

// TestPublishingPreservesLargeStringAttempt verifies that a valid parsed
// attempt count survives the AMQP header without narrowing to int32.
func TestPublishingPreservesLargeStringAttempt(t *testing.T) {
	t.Parallel()

	if strconv.IntSize < 64 {
		t.Skip("attempt exceeds a 32-bit int")
	}

	attempt := stringAttempt("2147483648")
	published := publishing("message-1", []byte("body"), attempt)

	if published.Headers[attemptHeader] != int64(2147483648) {
		t.Fatalf("attempt header = %v, want 2147483648", published.Headers[attemptHeader])
	}

	if got := headerAttempt(published.Headers); got != attempt {
		t.Fatalf("round-trip attempt = %d, want %d", got, attempt)
	}
}

// TestAttemptsSaturatesQuorumRedelivery prevents a large broker count from
// wrapping the attempt count and resetting the consumer's retry budget.
func TestAttemptsSaturatesQuorumRedelivery(t *testing.T) {
	t.Parallel()

	headers := amqp091.Table{attemptHeader: int64(math.MaxInt), "x-delivery-count": int64(1)}

	if got := attempts(headers, true); got != math.MaxInt {
		t.Fatalf("attempts = %d, want %d", got, math.MaxInt)
	}
}

// TestAttemptsSaturatesClassicRedelivery prevents the redelivery flag from
// wrapping the largest representable attempt count.
func TestAttemptsSaturatesClassicRedelivery(t *testing.T) {
	t.Parallel()

	headers := amqp091.Table{attemptHeader: int64(math.MaxInt)}

	if got := attempts(headers, true); got != math.MaxInt {
		t.Fatalf("attempts = %d, want %d", got, math.MaxInt)
	}
}

// TestAttemptsFallsBackToInitialDelivery verifies the initial attempt default.
func TestAttemptsFallsBackToInitialDelivery(t *testing.T) {
	t.Parallel()

	if got := attempts(nil, false); got != 1 {
		t.Fatalf("attempts = %d, want 1", got)
	}
}

// TestDeliverySettlementRejectsSecondOperation verifies single-settlement enforcement.
func TestDeliverySettlementRejectsSecondOperation(t *testing.T) {
	t.Parallel()

	delivery := &delivery{}
	called := 0

	err := delivery.settle(t.Context(), func() error {
		called++

		return nil
	})

	if err != nil {
		t.Fatal(err)
	}

	if called != 1 {
		t.Fatalf("calls = %d, want 1", called)
	}

	if err := delivery.settle(t.Context(), func() error {
		return nil
	}); !errors.Is(err, ErrDeliverySettled) {
		t.Fatalf("error = %v, want %v", err, ErrDeliverySettled)
	}
}

// TestDeliverySettlementAllowsRetryAfterOperationFailure verifies recovery after
// a failed settlement.
func TestDeliverySettlementAllowsRetryAfterOperationFailure(t *testing.T) {
	t.Parallel()

	delivery := &delivery{}

	err := delivery.settle(t.Context(), func() error {
		return errors.New("broker unavailable")
	})

	if err == nil {
		t.Fatal("expected an error")
	}

	if err := delivery.settle(t.Context(), func() error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestDeliverySettlementHonorsCanceledContext verifies canceled settlement rejection.
func TestDeliverySettlementHonorsCanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	delivery := &delivery{}

	err := delivery.settle(ctx, func() error {
		return nil
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want %v", err, context.Canceled)
	}
}

// TestDeliveryMessagePayloadCanBeHandledByConsumer verifies consumer-compatible
// payload decoding.
func TestDeliveryMessagePayloadCanBeHandledByConsumer(t *testing.T) {
	t.Parallel()

	message, err := deliveryMessage("work", amqp091.Delivery{
		Body: []byte(`{"name":"email","payload":"eyJpZCI6MX0="}`),
	})

	if err != nil {
		t.Fatal(err)
	}

	want := queue.Message{
		Name:     "email",
		Queue:    "work",
		Payload:  []byte(`{"id":1}`),
		Attempts: 1,
	}

	assertAMQPConsumerMessage(t, message, want)
}

// TestAttemptsCountsQuorumRedeliveries verifies that broker redeliveries
// contribute to attempts even when the original attempt header is unchanged.
func TestAttemptsCountsQuorumRedeliveries(t *testing.T) {
	t.Parallel()

	headers := amqp091.Table{attemptHeader: int32(1), "x-delivery-count": int64(3)}

	if got := attempts(headers, true); got != 4 {
		t.Fatalf("attempts = %d, want 4", got)
	}
}
