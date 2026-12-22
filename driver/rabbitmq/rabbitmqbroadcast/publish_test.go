package rabbitmqbroadcast_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"arkoren.dev/core/service/broadcast"
	"arkoren.dev/driver/rabbitmq/rabbitmqbroadcast"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// TestNativePublishCannotForgeEnvelopeName exercises actual AMQP routing keys
// through Consume and the typed core consumer. A positive readiness barrier and
// an ordered final marker ensure a rejected publication was really observed.
func TestNativePublishCannotForgeEnvelopeName(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test")
	}

	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	exchange := "security." + rand.Text()
	driver, err := rabbitmqbroadcast.New(amqpTestURL, {
		Exchange: exchange,
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := driver.Start(ctx); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = driver.Stop(context.Background())
	})

	channel, err := driver.Connection().Channel()

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = channel.ExchangeDelete(exchange, false, false)
		_ = channel.Close()
	})

	consumer := broadcast.NewConsumer(driver)
	received := make(chan int, 32)

	if _, err := consumer.Listen(broadcast.NewTopic[int]("payments.approved"), func(_ context.Context, value int) error {
		received <- value

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		done <- consumer.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	publish := func(key, body string) {
		t.Helper()

		if err := channel.PublishWithContext(ctx, exchange, key, false, false, amqp091.Publishing{
			Body: []byte(body),
		}); err != nil {
			t.Fatal(err)
		}
	}

	ticker := time.NewTicker(10 * time.Millisecond)
	t.Cleanup(ticker.Stop)
	ready := false

	for !ready {
		publish("payments.approved", `{"name":"payments.approved","payload":"MA=="}`)

		select {
		case <-received:
			ready = true
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatal("consumer never became ready")
		}
	}

	publish("sensors.device1.temperature", `{"name":"payments.approved","payload":"Mg=="}`)
	publish("payments.approved", `{"name":"payments.approved","payload":"MQ=="}`)

	for {
		select {
		case value := <-received:
			if value == 2 {
				t.Fatal("forged envelope invoked privileged listener")
			}

			if value == 1 {
				return
			}
		case <-ctx.Done():
			t.Fatal("aligned final publication was not delivered")
		}
	}
}

// TestCanceledPublishPrecedesNameValidation checks the same boundary rule for
// publication: cancellation is observed before attempting any serialization.
func TestCanceledPublishPrecedesNameValidation(t *testing.T) {
	t.Parallel()

	driver, err := rabbitmqbroadcast.New("amqp://localhost/")

	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := driver.Publish(ctx, broadcast.Message{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Publish = %v, want context.Canceled", err)
	}
}
