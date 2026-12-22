package smtpmail

import (
	"cmp"
	"context"
	"net"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/mail"
)

// Driver submits [mail.Message] values through an SMTP server. Each Send owns a
// separate connection; construction makes no network request. A configured driver
// can be shared by mail facades, and formatting it never reveals its credentials.
//
// Example:
//
//	driver, err := smtpmail.New("smtp.example.com", 587)
//	if err != nil {
//		panic(err)
//	}
//	_ = mail.New(driver)
type Driver struct {
	// host is the validated SMTP server hostname.
	host string
	// port is the validated SMTP server TCP port.
	port uint16
	// config retains the validated SMTP settings with the timeout resolved.
	config Options
	// dial opens SMTP network connections and is replaceable by tests.
	dial func(context.Context, string, string) (net.Conn, error)
}

// New creates an SMTP [Driver] for the server at host and port, with optional
// settings from trailing [Options] literals. When several are given, each
// non-zero field of a later one replaces the earlier value. The completed
// settings are copied, so the literals are not retained.
//
// host is the SMTP server hostname, also used for TLS server name verification
// and message ID generation; port is its TCP port (for example 587 for
// STARTTLS or 465 for implicit TLS). No connection is made until
// [Driver.Send].
//
// The connection is encrypted with STARTTLS unless [Options.TLSMode] says
// otherwise; plaintext requires an explicit [TLSModeNone]. A zero Timeout
// selects [DefaultTimeout] and only exactly -1 disables the bound.
//
// New returns an error when host is empty, port is zero, the TLS mode is
// invalid, only one of Username and Password is set, or credentials are set
// with [TLSModeNone].
//
// Example:
//
//	driver, err := smtpmail.New("smtp.example.com", 587, {
//		Username: "user",
//		Password: "secret",
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = driver
func New(host string, port uint16, layers ...Options) (*Driver, error) {
	settings := options.Merge(layers)
	settings.TLSMode = cmp.Or(settings.TLSMode, TLSModeStartTLS)

	if err := validateConnectionConfig(host, port, settings); err != nil {
		return nil, err
	}

	if err := validateCredentials(settings); err != nil {
		return nil, err
	}

	// Timeout is stored resolved: positive bounds the exchange, -1 disables it.
	// Any other negative value keeps the default instead of removing the bound.
	if settings.Timeout != -1 {
		settings.Timeout = cmp.Or(max(settings.Timeout, 0), DefaultTimeout)
	}

	dialer := &net.Dialer{}

	return &Driver{
		host:   host,
		port:   port,
		config: settings,
		dial:   dialer.DialContext,
	}, nil
}

var _ mail.Driver = (*Driver)(nil)
