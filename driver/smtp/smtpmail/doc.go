// Package smtpmail provides an SMTP [mail.Driver].
//
// Connections use STARTTLS by default ([TLSModeStartTLS]); [TLSModeImplicit]
// uses TLS from the first byte. Plaintext needs an explicit
// [Options.TLSMode] with [TLSModeNone], limited to unauthenticated trusted-local
// delivery such as a Mailpit development server. Credentials require an
// encrypted mode. Options redacts its password when formatted.
//
// [Options.Timeout] (30 seconds by default; exactly -1 disables it) bounds
// dialing and the SMTP exchange when the context passed to Send has no earlier
// deadline. Cancellation also interrupts established-connection I/O, even with a
// disabled timeout. A canceled DATA acknowledgement leaves acceptance unknown; retrying
// can duplicate mail. QUIT failures after acknowledged DATA do not revoke success.
// New validates the merged [Options] literals and copies them before
// publication. Formatting Driver never discloses credentials; Options formatting
// redacts its password. Neither guarantee sanitizes provider errors or message contents.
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
//	_ = driver // Pass to mail.New; Send opens each connection.
package smtpmail
