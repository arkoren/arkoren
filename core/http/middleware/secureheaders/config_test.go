package secureheaders

import "testing"

// TestCompleteAppliesEverySetting verifies each value replaces its default and
// that a later literal replaces an earlier one field by field.
func TestCompleteAppliesEverySetting(t *testing.T) {
	t.Parallel()

	config := complete([]Options{{
		ContentTypeOptions: "x",
		FrameOptions:       "b",
	}, {
		ContentTypeOptions:      "a",
		ReferrerPolicy:          "c",
		XSSProtection:           "d",
		StrictTransportSecurity: "e",
		ContentSecurityPolicy:   "f",
		PermissionsPolicy:       "g",
	}})

	want := headers{
		contentTypeOptions:      "a",
		frameOptions:            "b",
		referrerPolicy:          "c",
		xssProtection:           "d",
		strictTransportSecurity: "e",
		contentSecurityPolicy:   "f",
		permissionsPolicy:       "g",
	}

	if config != want {
		t.Fatalf("config = %#v, want %#v", config, want)
	}
}

// TestCompleteStartsFromRecommendedDefaults verifies the secure defaults,
// including no HSTS and no Permissions-Policy.
func TestCompleteStartsFromRecommendedDefaults(t *testing.T) {
	t.Parallel()

	want := headers{
		contentTypeOptions:    "nosniff",
		frameOptions:          "DENY",
		referrerPolicy:        "strict-origin-when-cross-origin",
		xssProtection:         "0",
		contentSecurityPolicy: "frame-ancestors 'none'",
	}

	if config := complete(nil); config != want {
		t.Fatalf("config = %#v, want %#v", config, want)
	}
}
