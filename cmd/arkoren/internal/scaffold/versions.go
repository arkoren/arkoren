package scaffold

// ModulePins is the version of every Arkoren module that generated projects
// require. `arkoren new` writes core and ark/mcp into go.mod; `arkoren add ark`
// fetches the others with go get at exactly these versions instead of letting
// go mod tidy resolve the latest release, so generated code always builds
// against the modules it was written for.
//
// The Go 1.28 API has no release yet, so most entries are pseudo-versions of
// commit cff4390dc4a3774b126aee808b5bf7c6c4af8174, the last commit that changed
// the API the templates use. foundation/key and foundation/totp did not change
// and keep their released versions. Replace the pseudo-versions with the
// release versions once they exist, using the versions the release plan
// proposes (`arkoren-ci release plan`), and bump an entry in the same change as
// any template or API change that needs a newer module. The map is the only
// place that holds these versions; the data of go.mod.tmpl reads it.
var ModulePins = map[string]string{
	"arkoren.dev/ark/iam":         "v0.8.2-0.20261222170257-cff4390dc4a3",
	"arkoren.dev/ark/mcp":         "v0.3.1-0.20261222170257-cff4390dc4a3",
	"arkoren.dev/ark/oauth":       "v0.9.2-0.20261222170257-cff4390dc4a3",
	"arkoren.dev/core":            "v0.23.3-0.20261222170257-cff4390dc4a3",
	"arkoren.dev/driver/aes":      "v0.2.2-0.20261222170257-cff4390dc4a3",
	"arkoren.dev/driver/argon2":   "v0.1.1-0.20261222170257-cff4390dc4a3",
	"arkoren.dev/driver/sqlite":   "v0.1.1-0.20261222170257-cff4390dc4a3",
	"arkoren.dev/foundation/key":  "v0.2.0",
	"arkoren.dev/foundation/totp": "v0.2.0",
}
