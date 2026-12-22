package cors

import (
	"net/http"
	"reflect"
	"testing"
	"time"
)

// TestCompletedSettingsAppliesDefaults verifies the default CORS configuration.
func TestCompletedSettingsAppliesDefaults(t *testing.T) {
	t.Parallel()

	config := complete(nil)

	if !reflect.DeepEqual(config.AllowedOrigins, []string{"*"}) || config.MaxAge != 5*time.Minute ||
		!reflect.DeepEqual(config.AllowedMethods, []string{http.MethodGet, http.MethodPost, http.MethodHead}) {
		t.Fatalf("config = %#v", config)
	}
}

// TestCompletedSettingsMergeLayers verifies each setting and that the last
// literal wins.
func TestCompletedSettingsMergeLayers(t *testing.T) {
	t.Parallel()

	config := complete([]Options{{
		AllowedOrigins: {
			"https://a.example",
		},
		AllowedMethods: {
			http.MethodPut,
		},
		AllowedHeaders: {
			"X-A",
		},
		ExposedHeaders: {
			"X-B",
		},
		AllowCredentials: true,
		MaxAge:           time.Minute,
	}, {
		MaxAge: 90 * time.Second,
	}})

	want := Options{
		AllowedOrigins:   []string{"https://a.example"},
		AllowedMethods:   []string{http.MethodPut},
		AllowedHeaders:   []string{"X-A"},
		ExposedHeaders:   []string{"X-B"},
		AllowCredentials: true,
		MaxAge:           90 * time.Second,
	}

	if !reflect.DeepEqual(config, want) {
		t.Fatalf("config = %#v, want %#v", config, want)
	}
}

// TestEmptyListsStayEmptyAndLastListWins checks the stricter reading of an
// explicitly empty list: it grants nothing, and a later empty list clears an
// earlier non-empty one.
func TestEmptyListsStayEmptyAndLastListWins(t *testing.T) {
	t.Parallel()

	config := complete([]Options{{
		AllowedOrigins: {
			"https://a.example",
		},
		AllowedMethods: {
			http.MethodPut,
		},
	}, {
		AllowedOrigins: {},
		AllowedHeaders: {},
	}})

	if config.AllowedOrigins == nil || len(config.AllowedOrigins) != 0 {
		t.Fatalf("origins = %#v, want empty non-nil", config.AllowedOrigins)
	}

	if config.AllowedHeaders == nil || len(config.AllowedHeaders) != 0 {
		t.Fatalf("headers = %#v, want empty non-nil", config.AllowedHeaders)
	}

	if !reflect.DeepEqual(config.AllowedMethods, []string{http.MethodPut}) {
		t.Fatalf("methods = %#v", config.AllowedMethods)
	}
}

// TestAllowListsAreCopied checks that the published lists do not alias the
// caller's slices.
func TestAllowListsAreCopied(t *testing.T) {
	t.Parallel()

	origins := []string{"https://app.example.com"}
	methods := []string{http.MethodGet}
	headers := []string{"X-Request-ID"}
	exposed := []string{"X-Trace-ID"}
	config := complete([]Options{{
		AllowedOrigins: origins,
		AllowedMethods: methods,
		AllowedHeaders: headers,
		ExposedHeaders: exposed,
	}})

	origins[0], methods[0], headers[0], exposed[0] = "x", "x", "x", "x"

	if config.AllowedOrigins[0] != "https://app.example.com" || config.AllowedMethods[0] != http.MethodGet ||
		config.AllowedHeaders[0] != "X-Request-ID" || config.ExposedHeaders[0] != "X-Trace-ID" {
		t.Fatalf("published settings alias caller slices: %#v", config)
	}
}
