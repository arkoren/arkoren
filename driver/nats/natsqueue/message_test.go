package natsqueue

import (
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"testing"
	"time"

	"arkoren.dev/core/service/queue"
	"github.com/nats-io/nats.go"
)

// TestMarshalMessagePreservesFullEnvelope verifies every job message field survives encoding.
func TestMarshalMessagePreservesFullEnvelope(t *testing.T) {
	t.Parallel()

	want := queue.Message{
		ID:       "job-1",
		Name:     "email",
		Queue:    "work",
		Payload:  []byte(`{"id":1}`),
		Attempts: 9,
	}

	body, err := marshalMessage(want)

	if err != nil {
		t.Fatal(err)
	}

	var got queue.Message

	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}

	if !jetStreamEnvelopeEqual(got, want) {
		t.Fatalf("message = %#v, want %#v", got, want)
	}
}

// TestNewMessageIDIsOpaqueAndNonEmpty verifies generated identifiers are nonempty Base64 values.
func TestNewMessageIDIsOpaqueAndNonEmpty(t *testing.T) {
	t.Parallel()

	id, err := newMessageID()

	if err != nil {
		t.Fatal(err)
	}

	if id == "" {
		t.Fatal("message ID is empty")
	}

	_, err = base64.RawURLEncoding.DecodeString(id)

	if err != nil {
		t.Fatal(err)
	}
}

// TestDecodeMessageRejectsMalformedEnvelope verifies malformed message bodies are rejected.
func TestDecodeMessageRejectsMalformedEnvelope(t *testing.T) {
	t.Parallel()

	_, err := decodeMessage("work", &nats.Msg{
		Data: []byte("not JSON"),
	})

	if !errors.Is(err, ErrInvalidDelivery) {
		t.Fatalf("error = %v, want %v", err, ErrInvalidDelivery)
	}
}

// TestDeliveryRetryRejectsNegativeDelay verifies negative retry delays are rejected.
func TestDeliveryRetryRejectsNegativeDelay(t *testing.T) {
	t.Parallel()

	delivery := newDelivery(&Driver{}, &nats.Msg{}, queue.Message{})

	err := delivery.Retry(t.Context(), -time.Second)

	if !errors.Is(err, ErrUnsupportedRetryDelay) {
		t.Fatalf("error = %v, want %v", err, ErrUnsupportedRetryDelay)
	}
}

// TestDeliverySettlementRejectsSecondOperation verifies a delivery cannot settle twice.
func TestDeliverySettlementRejectsSecondOperation(t *testing.T) {
	t.Parallel()

	delivery := newDelivery(&Driver{}, &nats.Msg{}, queue.Message{})

	if delivery == nil {
		t.Fatal("delivery is nil")
	}

	if err := delivery.settle(t.Context(), func() error {
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	err := delivery.settle(t.Context(), func() error {
		return nil
	})

	if !errors.Is(err, ErrDeliverySettled) {
		t.Fatalf("error = %v, want %v", err, ErrDeliverySettled)
	}
}

// TestFailureMessageIncludesSafeEnvelope verifies failure messages retain the safe envelope.
func TestFailureMessageIncludesSafeEnvelope(t *testing.T) {
	t.Parallel()

	message := failureMessage{
		Message: queue.Message{
			ID:      "job-1",
			Queue:   "work",
			Payload: []byte{},
		},
		Error:      errorText(errors.New("failed")),
		RawMessage: "not JSON",
	}

	body, err := json.Marshal(message)

	if err != nil {
		t.Fatal(err)
	}

	var got failureMessage

	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}

	if !failureMessagesEqual(got, message) {
		t.Fatalf("failure message = %#v, want %#v", got, message)
	}
}
