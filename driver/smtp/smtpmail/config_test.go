package smtpmail_test

import (
	"fmt"
	"strings"

	"arkoren.dev/core/service/mail"
	"arkoren.dev/driver/smtp/smtpmail"
)

// ExampleOptions constructs an SMTP mailer without connecting to a server.
// The default timeout policy is reusable and is applied only at construction.
func ExampleOptions() {
	policy := smtpmail.Options{
		Timeout: smtpmail.DefaultTimeout,
	}

	driver, err := smtpmail.New("smtp.example.com", 587, policy)

	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(mail.New(driver).Driver() == driver)
	// Output: true
}

// ExampleOptions_String demonstrates all option fields and the three safe
// formatting protocols without constructing a driver or sending mail.
func ExampleOptions_String() {
	config := smtpmail.Options{
		Username: "user",
		Password: "secret",
		TLSMode:  smtpmail.TLSModeStartTLS,
		Timeout:  smtpmail.DefaultTimeout,
	}

	fmt.Println(strings.Contains(config.String(), "[REDACTED]"))
	fmt.Println(strings.Contains(config.GoString(), "[REDACTED]"))
	fmt.Println(strings.Contains(config.LogValue().String(), "[REDACTED]"))
	// Output:
	// true
	// true
	// true
}
