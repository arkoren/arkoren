package locale

import (
	"testing"

	"arkoren.dev/foundation/validate"
)

// TestCatalogDetachesBothMapLayers checks capture and publication ownership.
// Editing either caller map layer cannot change fixed translations.
func TestCatalogDetachesBothMapLayers(t *testing.T) {
	t.Parallel()

	catalog := validate.Catalog{
		Default: "en",
		Locales: map[string]validate.Messages{
			"en": {
				"required": "original",
			},
		},
	}
	config := complete([]Options{{
		Catalog: catalog,
	}})

	catalog.Locales["en"]["required"] = "changed after publication"
	catalog.Locales["es"] = validate.Messages{}

	if config.Catalog.Locales["en"]["required"] != "original" || len(config.Catalog.Locales) != 1 {
		t.Fatal("published translations alias caller maps")
	}
}

// TestZeroCatalogIsBuiltInEnglish checks the default catalog and that a later
// literal replaces a nonzero catalog whole.
func TestZeroCatalogIsBuiltInEnglish(t *testing.T) {
	t.Parallel()

	config := complete(nil)

	if config.Catalog.Default != "en" || len(config.Catalog.Locales) != 1 {
		t.Fatalf("catalog = %#v", config.Catalog)
	}

	config = complete([]Options{{
		Catalog: validate.Catalog{Default: "es"},
	}, {
		Catalog: validate.Catalog{Default: "pt"},
	}})

	if config.Catalog.Default != "pt" {
		t.Fatalf("default = %q, want the later catalog", config.Catalog.Default)
	}
}
