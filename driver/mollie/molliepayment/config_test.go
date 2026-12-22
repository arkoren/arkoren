package molliepayment_test

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"arkoren.dev/driver/mollie/molliepayment"
)

// TestConstructionLaterLiteralWins checks later literals replace earlier fields
// and the driver copies the borrowed client, so changing it afterwards cannot
// alter the published driver.
func TestConstructionLaterLiteralWins(t *testing.T) {
	t.Parallel()

	client := &http.Client{Timeout: time.Second}

	driver, err := molliepayment.New("test_example", {
		HTTPClient: client,
		WebhookURL: "https://shop.example/first",
	}, {
		WebhookURL: "https://shop.example/final",
	})

	if err != nil {
		t.Fatal(err)
	}

	client.Timeout = time.Minute

	if driver.HTTPClient() == client || driver.HTTPClient().Timeout != time.Second {
		t.Fatal("retained client changed published settings")
	}

	driver.HTTPClient().Transport = roundTrip(func(request *http.Request) (*http.Response, error) {
		var body map[string]any

		if err := json.UnmarshalRead(request.Body, &body); err != nil {
			t.Fatal(err)
		}

		if body["webhookUrl"] != "https://shop.example/final" {
			t.Fatal("later literal did not replace callback URL")
		}

		return response(201, `{"id":"tr_example","status":"pending","amount":{"currency":"EUR","value":"12.00"}}`), nil
	})

	if _, err := driver.CreateCheckout(t.Context(), checkoutRequest()); err != nil {
		t.Fatal(err)
	}
}

// TestConstructorNeverDispatches verifies credential validation and option
// handling are entirely local, even with a transport that cannot be used.
func TestConstructorNeverDispatches(t *testing.T) {
	t.Parallel()

	_, err := molliepayment.New("invalid-secret", {
		HTTPClient: &http.Client{
			Transport: roundTrip(func(_ *http.Request) (*http.Response, error) {
				t.Fatal("constructor performed HTTP")

				return nil, io.EOF
			}),
		},
	})

	if err == nil || strings.Contains(err.Error(), "invalid-secret") {
		t.Fatal("invalid credentials changed construction boundary or leaked")
	}
}

// TestConstructorRejectsUnsafeCallbackURLs checks callbacks cannot contain
// user-info credentials or unsupported insecure destinations.
func TestConstructorRejectsUnsafeCallbackURLs(t *testing.T) {
	t.Parallel()

	for _, destination := range []string{"http://shop.example/callback", "https://secret@shop.example/callback",
		"https://shop.example/callback#secret", "/callback", "https:///callback"} {
		_, err := molliepayment.New("test_example", {
			WebhookURL: destination,
		})

		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("unsafe callback accepted or echoed")
		}
	}
}

// TestConstructorDefaultsTimeoutAndDoesNotMutateRedirectPolicy ensures the
// driver's fixed redirect safety does not alter a caller's shared HTTP client.
func TestConstructorDefaultsTimeoutAndDoesNotMutateRedirectPolicy(t *testing.T) {
	t.Parallel()

	client := &http.Client{}

	driver, err := molliepayment.New("test_example", {
		HTTPClient: client,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.HTTPClient().Timeout != 30*time.Second || client.Timeout != 0 || client.CheckRedirect != nil {
		t.Fatal("default timeout or borrowed client ownership changed")
	}
}
