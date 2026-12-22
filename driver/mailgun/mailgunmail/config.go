package mailgunmail

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When [New] receives several literals,
// each non-zero field of a later one replaces the earlier value (see
// [options.Merge]). [NewFrom] takes no options: it uses the caller's already
// configured SDK client.
//
// Example:
//
//	driver, err := mailgunmail.New("mg.example.com", "private-key", {
//		Endpoint: "https://api.eu.mailgun.net",
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = driver
type Options struct {
	// Endpoint is the API base URL. Empty keeps the SDK's US default. New
	// delegates to SetAPIBase, which rejects API-version path segments such as
	// /v3 but does not fully validate URL syntax. Other URL errors can remain
	// deferred until Send. Supply a trusted absolute API base URL; a later
	// literal cannot reset it to empty.
	Endpoint string
}
