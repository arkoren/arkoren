package postmarkmail

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"arkoren.dev/core/service/mail"
)

// ExampleOptions constructs a mailer with a borrowed HTTP client.
// Construction makes no request and does not transfer ownership of the client
// or its transport to the driver.
func ExampleOptions() {
	client := &http.Client{Timeout: 10 * time.Second}
	driver, err := New("server-token", {
		HTTPClient: client,
	})

	if err != nil {
		fmt.Println(err)

		return
	}

	mailer := mail.New(driver)
	fmt.Println(mailer.Driver() == driver)
	// Output: true
}

// TestPostmarkHTTPClientSendsThroughClient verifies Send uses the borrowed client
// supplied to the construction draft, including its live transport.
func TestPostmarkHTTPClientSendsThroughClient(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"MessageID":"postmark-id"}`))
	}))
	t.Cleanup(server.Close)

	var calls atomic.Int64
	client := &http.Client{
		Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			calls.Add(1)

			return http.DefaultTransport.RoundTrip(request)
		}),
	}

	driver, err := New("postmark-token", {
		Endpoint:   server.URL + "/email",
		HTTPClient: client,
	})

	if err != nil {
		t.Fatal(err)
	}

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hi"}, {
		From: {
			Email: "sender@example.com",
		},
		Subject: "Hello",
	})

	if _, err := driver.Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	if calls.Load() != 1 {
		t.Fatalf("requests through the custom client = %d, want 1", calls.Load())
	}
}

// roundTripFunc adapts a function to [http.RoundTripper].
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip passes request to the fixture transport function. Its response and
// error propagate unchanged so tests can inspect HTTP client injection.
func (roundTrip roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

// TestConstructionLaterLiteralWins verifies each non-zero field of a later
// literal replaces the earlier one and the borrowed client stays live.
func TestConstructionLaterLiteralWins(t *testing.T) {
	t.Parallel()

	first := &http.Client{
		Timeout: time.Second,
	}
	client := &http.Client{
		Timeout: 3 * time.Second,
	}

	driver, err := New("token", {
		Endpoint:   "https://old.example.com/email",
		HTTPClient: first,
	}, {
		Endpoint: "https://api.example.com/email",
	}, {
		HTTPClient: client,
	}, {
		Endpoint:   "",
		HTTPClient: nil,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.endpoint != "https://api.example.com/email" {
		t.Fatalf("endpoint = %s", driver.endpoint)
	}

	if driver.http != client {
		t.Fatal("borrowed HTTP client was replaced or cloned")
	}

	client.Timeout = 2 * time.Second

	if driver.http.Timeout != 2*time.Second {
		t.Fatal("live HTTP client was recursively cloned")
	}
}

// TestConstructionEmptyLiteralsKeepDefaults verifies absent and empty literals
// select the production endpoint and separate default HTTP clients.
func TestConstructionEmptyLiteralsKeepDefaults(t *testing.T) {
	t.Parallel()

	var layers []Options
	driver, err := New("token", layers...)

	if err != nil {
		t.Fatal(err)
	}

	other, err := New("token", Options{})

	if err != nil {
		t.Fatal(err)
	}

	if driver.endpoint != "https://api.postmarkapp.com/email" || other.endpoint != driver.endpoint {
		t.Fatal("empty literals changed endpoint defaults")
	}

	if driver.http.Timeout != 30*time.Second || other.http == driver.http {
		t.Fatal("default HTTP client timeout or ownership changed")
	}
}

// TestConstructionRejectsEmptyToken verifies the required token is checked
// whatever the options say.
func TestConstructionRejectsEmptyToken(t *testing.T) {
	t.Parallel()

	if _, err := New("", {
		Endpoint: "https://api.example.com/email",
	}); err == nil {
		t.Fatal("empty token accepted")
	}
}
