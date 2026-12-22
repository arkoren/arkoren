package openaillm

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

// TestDefaultsAndExplicitSettings checks the endpoint defaults and that the
// explicit StrictOff, zero retries and zero batch size keep their meanings.
func TestDefaultsAndExplicitSettings(t *testing.T) {
	t.Parallel()

	driver, err := New()

	if err != nil {
		t.Fatal(err)
	}

	if !driver.strict || driver.config.MaxRetries != 0 || driver.config.EmbedBatchSize != 2048 {
		t.Fatal("default settings changed")
	}

	driver, err = New({
		StrictSchemas:  StrictOff,
		MaxRetries:     0,
		EmbedBatchSize: 0,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.strict || driver.config.MaxRetries != 0 || driver.config.EmbedBatchSize != 2048 {
		t.Fatal("StrictOff or the zero values were overwritten")
	}
}

// TestNewFromAppliesLayersAndDefersHooks checks that later layers replace
// earlier fields, that native hooks do not run during construction, and that
// the injected SDK client is used as given.
func TestNewFromAppliesLayersAndDefersHooks(t *testing.T) {
	t.Parallel()

	hooks := 0
	client := openai.NewClient()
	driver, err := NewFrom(client, {
		API: ChatCompletions,
		ResponsesHook: func(*responses.ResponseNewParams) {
			hooks++
		},
	}, {
		ChatHook: func(*openai.ChatCompletionNewParams) {
			hooks++
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.config.API != ChatCompletions || driver.config.ChatHook == nil || driver.config.ResponsesHook == nil || hooks != 0 {
		t.Fatal("construction lost a layer or invoked a request hook")
	}
}

// TestConstructorsAcceptNoLayers verifies omitted and empty layers construct
// drivers with the ordinary defaults.
func TestConstructorsAcceptNoLayers(t *testing.T) {
	t.Parallel()

	if _, err := New(); err != nil {
		t.Fatal(err)
	}

	if _, err := New({}); err != nil {
		t.Fatal(err)
	}

	if _, err := NewFrom(openai.NewClient()); err != nil {
		t.Fatal(err)
	}
}

// TestInvalidSettingsAreRejectedBeforeDefaults verifies validation covers a
// connection value that NewFrom otherwise ignores.
func TestInvalidSettingsAreRejectedBeforeDefaults(t *testing.T) {
	t.Parallel()

	_, err := NewFrom(openai.NewClient(), {
		MaxRetries: -1,
	}, {
		Project: "ignored",
	})

	if err == nil {
		t.Fatal("negative MaxRetries accepted")
	}
}

// TestOptionsRedactAPIKey verifies formatting never prints the API key.
func TestOptionsRedactAPIKey(t *testing.T) {
	t.Parallel()

	settings := Options{
		APIKey: "sk-secret-value",
	}

	for _, text := range []string{settings.String(), settings.GoString(), fmt.Sprintf("%v", settings), fmt.Sprint(settings.LogValue())} {
		if strings.Contains(text, "sk-secret-value") {
			t.Fatalf("formatted options leaked the key: %s", text)
		}
	}
}

// TestAPIJSONUsesNames guards the configuration representation of both endpoint
// families, independently of the SDK's native endpoint types.
func TestAPIJSONUsesNames(t *testing.T) {
	t.Parallel()

	data, err := json.Marshal([]API{Responses, ChatCompletions})

	if err != nil {
		t.Fatal(err)
	}

	if string(data) != `["responses","chat_completions"]` {
		t.Fatalf("API JSON = %s", data)
	}

	var decoded API

	if err := json.Unmarshal([]byte(`"chat_completions"`), &decoded); err != nil {
		t.Fatal(err)
	}

	if decoded != ChatCompletions {
		t.Fatalf("decoded API = %q", decoded)
	}
}

// TestStrictModeJSONUsesNames guards explicit strict schema policy names rather
// than relying on numeric ordinals that change when constants are reordered.
func TestStrictModeJSONUsesNames(t *testing.T) {
	t.Parallel()

	data, err := json.Marshal([]StrictMode{StrictDefault, StrictOn, StrictOff})

	if err != nil {
		t.Fatal(err)
	}

	if string(data) != `["default","on","off"]` {
		t.Fatalf("strict mode JSON = %s", data)
	}
}

// TestEmptyAPISelectsResponses verifies an omitted endpoint selects Responses
// with strict schemas.
func TestEmptyAPISelectsResponses(t *testing.T) {
	t.Parallel()

	driver, err := New({})

	if err != nil {
		t.Fatal(err)
	}

	if driver.config.API != Responses || driver.config.StrictSchemas != StrictDefault || !driver.strict {
		t.Fatal("omitted endpoint did not select Responses and strict schemas")
	}
}

// TestChatDefaultDisablesStrictSchemas verifies normalization does not apply the
// Responses strict default to compatible Chat Completions servers.
func TestChatDefaultDisablesStrictSchemas(t *testing.T) {
	t.Parallel()

	driver, err := New({
		API: ChatCompletions,
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.config.StrictSchemas != StrictDefault || driver.strict {
		t.Fatal("Chat Completions enabled strict schemas by default")
	}
}

// TestStrictOnOverridesChatDefault verifies StrictOn applies to Chat Completions.
func TestStrictOnOverridesChatDefault(t *testing.T) {
	t.Parallel()

	driver, err := New({
		API:           ChatCompletions,
		StrictSchemas: StrictOn,
	})

	if err != nil {
		t.Fatal(err)
	}

	if !driver.strict {
		t.Fatal("StrictOn did not enable strict schemas")
	}
}
