package postmarkmail

import "net/http"

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When [New] receives several literals,
// each non-zero field of a later one replaces the earlier value (see
// [options.Merge]). A later literal cannot reset a field to its default.
//
// Example:
//
//	driver, err := postmarkmail.New("server-token", {
//		HTTPClient: &http.Client{
//			Timeout: 10 * time.Second,
//		},
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = driver
type Options struct {
	// Endpoint is the send-email URL. Empty uses
	// https://api.postmarkapp.com/email. New does not validate a nonempty URL;
	// malformed URLs fail when Send constructs its request. Set it to the
	// trusted final URL: Send never follows redirects.
	Endpoint string

	// HTTPClient is the borrowed request client. Nil uses a fresh client with a
	// 30-second timeout. Send reads the client's current settings into a
	// shallow copy and replaces only CheckRedirect: no redirects are followed
	// and the supplied callback is not invoked. The caller's client is not
	// modified or closed. Its transport and cookie jar remain shared, not cloned
	// or closed; their ownership remains with the caller. Configure the client
	// before concurrent use and trust its transport with credentials and mail.
	// Pass a transport from [telemetry.Telemetry.Transport] to trace the HTTP
	// calls.
	//
	// [telemetry.Telemetry.Transport]: https://pkg.go.dev/arkoren.dev/core/service/telemetry#Telemetry.Transport
	HTTPClient *http.Client
}
