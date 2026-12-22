package mailgunmail

import (
	"testing"

	"github.com/mailgun/mailgun-go/v5"
)

// TestConstructionLaterLiteralWins verifies a later literal's endpoint
// replaces the earlier one and an empty endpoint keeps it.
func TestConstructionLaterLiteralWins(t *testing.T) {
	t.Parallel()

	driver, err := New("mg.example.com", "key", {
		Endpoint: "https://old.example.com",
	}, {
		Endpoint: "https://api.eu.mailgun.net",
	}, {
		Endpoint: "",
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.Client().APIBase() != "https://api.eu.mailgun.net" {
		t.Fatalf("endpoint = %s", driver.Client().APIBase())
	}
}

// TestConstructionEmptyLiteralsKeepSDKDefaults verifies absent and empty
// literals keep the SDK's default endpoint.
func TestConstructionEmptyLiteralsKeepSDKDefaults(t *testing.T) {
	t.Parallel()

	var layers []Options

	driver, err := New("mg.example.com", "key", layers...)

	if err != nil {
		t.Fatal(err)
	}

	other, err := New("mg.example.com", "key", Options{})

	if err != nil {
		t.Fatal(err)
	}

	want := mailgun.NewMailgun("key").APIBase()

	if driver.Client().APIBase() != want || other.Client().APIBase() != want {
		t.Fatal("empty literals changed SDK defaults")
	}
}

// TestConstructionRejectsEmptyDomain preserves required domain validation.
func TestConstructionRejectsEmptyDomain(t *testing.T) {
	t.Parallel()

	if _, err := New("", "key", {
		Endpoint: "https://api.eu.mailgun.net",
	}); err == nil {
		t.Fatal("empty domain accepted")
	}
}

// TestConstructionRejectsEmptyAPIKey preserves required secret validation.
func TestConstructionRejectsEmptyAPIKey(t *testing.T) {
	t.Parallel()

	if _, err := New("mg.example.com", ""); err == nil {
		t.Fatal("empty API key accepted")
	}
}

// TestConstructionRejectsInvalidEndpoint preserves SDK endpoint validation
// without making a network request.
func TestConstructionRejectsInvalidEndpoint(t *testing.T) {
	t.Parallel()

	_, err := New("mg.example.com", "key", {
		Endpoint: "https://api.mailgun.net/v3",
	})

	if err == nil {
		t.Fatal("invalid endpoint accepted")
	}
}

// TestNewFromBorrowsConfiguredClient verifies the settings-free constructor
// preserves native identity and leaves the owner's endpoint untouched.
func TestNewFromBorrowsConfiguredClient(t *testing.T) {
	t.Parallel()

	client := mailgun.NewMailgun("key")

	if err := client.SetAPIBase("https://api.eu.mailgun.net"); err != nil {
		t.Fatal(err)
	}

	driver, err := NewFrom(client, "mg.example.com")

	if err != nil {
		t.Fatal(err)
	}

	if driver.Client() != client || client.APIBase() != "https://api.eu.mailgun.net" {
		t.Fatal("NewFrom replaced or reconfigured caller client")
	}
}

// TestNewFromRejectsNilClient preserves validation without adding settings.
func TestNewFromRejectsNilClient(t *testing.T) {
	t.Parallel()

	if _, err := NewFrom(nil, "mg.example.com"); err == nil {
		t.Fatal("nil client accepted")
	}
}

// TestNewFromRejectsEmptyDomain preserves the required domain absent from the
// SDK client without adding a callback to this settings-free constructor.
func TestNewFromRejectsEmptyDomain(t *testing.T) {
	t.Parallel()

	if _, err := NewFrom(mailgun.NewMailgun("key"), ""); err == nil {
		t.Fatal("empty domain accepted")
	}
}
