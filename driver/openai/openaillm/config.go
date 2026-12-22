package openaillm

import (
	"cmp"
	"fmt"
	"net/http"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"

	"arkoren.dev/core/options"
)

// API selects the OpenAI endpoint family a [Driver] speaks. Its string value
// can be stored in configuration; an empty value selects [Responses].
//
// Example:
//
//	api := openaillm.API("chat_completions")
//	_ = api == openaillm.ChatCompletions
type API string

const (
	// Responses uses the Responses API (POST /responses). It is the default.
	// Requests default to stateless: before a native hook, the driver sends
	// store=false and asks for encrypted reasoning content so reasoning
	// survives a round trip through the caller's own history. A ResponsesHook can
	// override these settings; store=false does not prevent provider retention.
	//
	// Example:
	//
	//	api := openaillm.Responses
	//	_ = string(api) // "responses"
	Responses API = "responses"

	// ChatCompletions uses the Chat Completions API (POST
	// /chat/completions), which most OpenAI-compatible servers implement.
	//
	// Example:
	//
	//	api := openaillm.ChatCompletions
	//	_ = string(api) // "chat_completions"
	ChatCompletions API = "chat_completions"
)

// StrictMode says whether the driver sends tool and output schemas in OpenAI's
// strict mode. Empty settings select [StrictDefault]; string values are suitable
// for configuration and JSON without an ordinal-to-name translation.
//
// Example:
//
//	mode := openaillm.StrictOn
//	_ = string(mode) // "on"
type StrictMode string

const (
	// StrictDefault enables strict schemas for [Responses] and disables them
	// for [ChatCompletions], because OpenAI-compatible servers usually reject
	// the strict-mode keywords. Empty settings also select this behavior.
	//
	// Example:
	//
	//	mode := openaillm.StrictDefault
	//	_ = string(mode) // "default"
	StrictDefault StrictMode = "default"

	// StrictOn always sends strict schemas, rewriting them as described on
	// [Driver].
	//
	// Example:
	//
	//	mode := openaillm.StrictOn
	//	_ = string(mode) // "on"
	StrictOn StrictMode = "on"

	// StrictOff never rewrites schemas and sends them with strict=false.
	//
	// Example:
	//
	//	mode := openaillm.StrictOff
	//	_ = string(mode) // "off"
	StrictOff StrictMode = "off"
)

// Options configures [New] and [NewFrom]. Every field is optional and its zero
// value selects the default documented on the field. When a constructor
// receives several literals, each non-zero field of a later one replaces the
// earlier value (see [options.Merge]). A field cannot be reset to its zero
// value by a later layer.
//
// Fields marked as connection settings configure the SDK client built by [New]
// and are ignored by [NewFrom], whose client the caller already configured;
// NewFrom still validates them. Every other field applies to both constructors.
// Formatting and slog methods redact APIKey, so logging an Options value never
// prints the key. The HTTP client, hooks and their captures remain shared, not
// recursively cloned.
//
// Example:
//
//	driver, err := openaillm.New({
//		BaseURL: "http://localhost:11434/v1",
//		API:     openaillm.ChatCompletions,
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
type Options struct {
	// APIKey is the bearer token (connection setting). The default, empty, lets
	// the SDK read the OPENAI_API_KEY environment variable; servers without
	// authentication need none. Formatting redacts it; reading the field returns
	// the secret.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		APIKey: os.Getenv("OPENAI_API_KEY"),
	//	}
	//	_ = record.String() // Contains [REDACTED], not the key.
	APIKey string

	// BaseURL is the API root, such as "http://localhost:11434/v1" for Ollama
	// (connection setting). The default, empty, lets the SDK read OPENAI_BASE_URL
	// and otherwise use https://api.openai.com/v1.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		BaseURL: "http://localhost:11434/v1",
	//	}
	//	_ = record.BaseURL
	BaseURL string

	// API selects the endpoint family. The default, empty, is [Responses].
	// Unknown values fail construction.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		API: openaillm.ChatCompletions,
	//	}
	//	_ = record.API
	API API

	// MaxRetries is how many times the SDK retries a failed request (connection
	// setting). The default, 0, turns the SDK's retries off, because the llm
	// contract leaves retrying to the caller; an explicit 0 is the same, so a
	// zero never enables the SDK's own retries. Negative values are rejected by
	// the constructors.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		MaxRetries: 2,
	//	}
	//	_ = record.MaxRetries
	MaxRetries int

	// HTTPClient is the client used for requests (connection setting). The
	// default, nil, uses the SDK's client.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		HTTPClient: http.DefaultClient,
	//	}
	//	_ = record.HTTPClient
	HTTPClient *http.Client

	// Organization is sent as the OpenAI-Organization header (connection
	// setting). The default, empty, falls back to OPENAI_ORG_ID.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		Organization: "org-example",
	//	}
	//	_ = record.Organization
	Organization string

	// Project is sent as the OpenAI-Project header (connection setting). The
	// default, empty, falls back to OPENAI_PROJECT_ID.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		Project: "proj-example",
	//	}
	//	_ = record.Project
	Project string

	// StrictSchemas selects strict-mode schemas. The default, empty, is
	// [StrictDefault]: strict for [Responses], not strict for [ChatCompletions].
	// [StrictOff] explicitly disables rewriting, including for Responses, and
	// [StrictOn] enables it for both. Unknown values fail construction.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		StrictSchemas: openaillm.StrictOff,
	//	}
	//	_ = record.StrictSchemas
	StrictSchemas StrictMode

	// EmbedBatchSize is the largest number of inputs sent in one embeddings
	// request. The default, 0, is 2048, OpenAI's limit. Negative values are
	// rejected by the constructors.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		EmbedBatchSize: 32,
	//	}
	//	_ = record.EmbedBatchSize
	EmbedBatchSize int

	// ResponsesHook, when non-nil, receives every [responses.ResponseNewParams]
	// just before it is sent in [Responses] mode, to set sampling parameters,
	// hosted tools, service tiers, and other native settings. It may modify the
	// parameters; it must not retain them. It runs per request, never during
	// construction.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		ResponsesHook: func(params *responses.ResponseNewParams) {
	//			params.Temperature = openai.Float(0.2)
	//		},
	//	}
	//	_ = record.ResponsesHook
	ResponsesHook func(*responses.ResponseNewParams)

	// ChatHook, when non-nil, receives every [openai.ChatCompletionNewParams]
	// just before it is sent in [ChatCompletions] mode. The same rules as
	// ResponsesHook apply.
	//
	// Example:
	//
	//	record := openaillm.Options{
	//		ChatHook: func(params *openai.ChatCompletionNewParams) {
	//			params.Temperature = openai.Float(0.2)
	//		},
	//	}
	//	_ = record.ChatHook
	ChatHook func(*openai.ChatCompletionNewParams)
}

// defaultEmbedBatchSize is OpenAI's limit on inputs per embeddings request.
const defaultEmbedBatchSize = 2048

// resolve merges layers, validates the result and fills the defaults of the
// settings shared by [New] and [NewFrom].
func resolve(layers []Options) (Options, error) {
	settings := options.Merge(layers)

	if err := settings.validate(); err != nil {
		return Options{}, err
	}

	settings.API = cmp.Or(settings.API, Responses)
	settings.StrictSchemas = cmp.Or(settings.StrictSchemas, StrictDefault)
	settings.EmbedBatchSize = cmp.Or(settings.EmbedBatchSize, defaultEmbedBatchSize)

	return settings, nil
}

// validate reports the first invalid setting.
func (settings Options) validate() error {
	switch {
	case settings.API != "" && settings.API != Responses && settings.API != ChatCompletions:
		return fmt.Errorf("openaillm: unknown API %q", settings.API)
	case settings.StrictSchemas != "" && settings.StrictSchemas != StrictDefault && settings.StrictSchemas != StrictOn && settings.StrictSchemas != StrictOff:
		return fmt.Errorf("openaillm: unknown StrictSchemas %q", settings.StrictSchemas)
	case settings.MaxRetries < 0:
		return fmt.Errorf("openaillm: MaxRetries %d is negative", settings.MaxRetries)
	case settings.EmbedBatchSize < 0:
		return fmt.Errorf("openaillm: EmbedBatchSize %d is negative", settings.EmbedBatchSize)
	}

	return nil
}
