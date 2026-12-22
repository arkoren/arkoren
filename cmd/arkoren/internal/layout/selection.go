package layout

import (
	"slices"
	"strings"

	"arkoren.dev/cmd/arkoren/internal/console"
)

// iamSelection is the validated feature set of one [Project.AddIAM] call, and
// the sign-in clients that internal/bootstrap already declares, which the
// generated IAM provider lists in the Providers of its options literal.
type iamSelection struct {
	with    []string
	clients []oauthClient
}

// has reports whether feature was selected.
func (selection iamSelection) has(feature string) bool {
	return slices.Contains(selection.with, feature)
}

// jobs reports whether the selection sends email, which needs the queue, the
// mailer and the IAMJobs provider.
func (selection iamSelection) jobs() bool {
	return selection.has("reset") || selection.has("verification")
}

// data returns the template fields of the generated files: one "true" per
// selected feature, Jobs when email is sent, one per declared sign-in client
// (named for its provider, such as Google), and the issuer name authenticator
// apps show.
func (selection iamSelection) data(issuer string) map[string]string {
	data := map[string]string{"Issuer": issuer}

	for _, feature := range selection.with {
		data[iamFeatureKeys[feature]] = "true"
	}

	if selection.jobs() {
		data["Jobs"] = "true"
	}

	for _, client := range selection.clients {
		data[client.identifier] = "true"
		data["Clients"] = "true"
	}

	return data
}

// fragments returns the fragment provider files of the selected features.
func (selection iamSelection) fragments() []iamFragment {
	return slices.DeleteFunc(slices.Clone(iamFragments), func(fragment iamFragment) bool {
		return !selection.has(fragment.feature)
	})
}

// providers returns the providers the generated files declare, which must not
// exist yet.
func (selection iamSelection) providers() []string {
	providers := []string{"IAM", "IAMRouter"}

	if selection.jobs() {
		providers = append(providers, "IAMJobs")
	}

	for _, fragment := range selection.fragments() {
		providers = append(providers, fragment.provider)
	}

	return providers
}

// prerequisites returns the shared providers the generated code uses, in
// dependency order.
func (selection iamSelection) prerequisites() []arkPrerequisite {
	required := []arkPrerequisite{{
		"Database",
		"database",
		"",
	}, {
		"Cache",
		"cache",
		"",
	}, {
		"Hasher",
		"hasher",
		"",
	}}

	if selection.jobs() || selection.has("two-factor") {
		required = append(required, secretsPrerequisite)
	}

	if selection.jobs() {
		required = append(required,
			arkPrerequisite{"LinkSigner", "link_signer", "LINK_KEY"}, arkPrerequisite{"Mailer", "mailer", ""},
			arkPrerequisite{"Queue", "queue", ""}, arkPrerequisite{"Dispatcher", "dispatcher", ""},
			arkPrerequisite{"Consumer", "consumer", ""}, arkPrerequisite{"Work", "work", ""})
	}

	if selection.has("two-factor") {
		required = append(required, arkPrerequisite{"TwoFactorKey", "two_factor_key", "TWO_FACTOR_KEY"})
	}

	return required
}

// environment returns the .env variables the selection can default safely,
// given the local base URL of the server: DATABASE_URL when database says
// the command writes the Database provider, the reset and verification page
// addresses, the redirect URL of each declared sign-in client and the key
// bindings of the providers written (variables, as [bindings] returns them),
// which hold file references and never key material. Secrets are never
// defaulted.
func (selection iamSelection) environment(database bool, keys []envVariable) func(baseURL string) []envVariable {
	return func(baseURL string) []envVariable {
		variables := slices.Clone(keys)

		if database {
			variables = append(variables, envVariable{name: "DATABASE_URL", value: "file:app.db"})
		}

		if selection.has("reset") {
			variables = append(variables, envVariable{name: "PASSWORD_RESET_URL", value: baseURL + "/reset-password"})
		}

		if selection.has("verification") {
			variables = append(variables, envVariable{name: "EMAIL_VERIFY_URL", value: baseURL + "/verify-email"})
		}

		for _, client := range selection.clients {
			variables = append(variables, client.redirect(baseURL))
		}

		return variables
	}
}

// steps lists what only the reader can do before the server starts, then the
// command that starts it: the key files of the providers written (written, as
// [Project.renderIAM] returns them), and notes on email delivery. The
// environment, migrations and routes need no step.
func (selection iamSelection) steps(written []arkPrerequisite) []console.Step {
	steps := keySteps(written)

	if selection.jobs() {
		steps = append(steps,
			console.Step{Text: "IAMJobs sends the emails in the process whose Compose lists it; with the memory queue that is the process that serves HTTP, " +
				"so move IAMJobs and Work to a worker when you swap the Queue driver, and deploy workers before enabling a new email feature"},
			console.Step{Text: "Replace the logging Mailer with a delivering driver before production"})
	}

	return append(steps, console.Step{
		Text:    "Start the server: it applies the migrations first and serves the identity routes under /auth, such as POST /auth/login",
		Command: "make run",
	})
}

// newIAMSelection validates the --with values and returns the selection with the
// sign-in clients internal/bootstrap declares. An unknown value is a usage
// error that lists the accepted ones; a sign-in provider, which moved to
// [Project.AddOAuth], also gets the command that adds it.
func (project *Project) newIAMSelection(with []string) (iamSelection, error) {
	for _, feature := range with {
		if client, found := findOAuthClient(feature); found {
			return iamSelection{}, console.Fail(console.TypeUsage,
				[]console.Step{{
					Text:    "Add the " + client.name + " sign-in client; add ark iam wires every declared client",
					Command: "arkoren add ark oauth " + client.name,
				}},
				"%q is not an add ark iam feature: sign-in providers are added with add ark oauth", feature)
		}

		if !slices.Contains(IAMFeatures, feature) {
			return iamSelection{}, console.UsageError("unknown feature %q for add ark iam; --with accepts %s", feature, strings.Join(IAMFeatures, ", "))
		}
	}

	selection := iamSelection{with: with}

	for _, client := range oauthClients {
		if project.declares("internal/bootstrap", client.identifier) {
			selection.clients = append(selection.clients, client)
		}
	}

	return selection, nil
}
