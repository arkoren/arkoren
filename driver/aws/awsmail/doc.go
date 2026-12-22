// Package awsmail provides an Amazon SES v2 [mail.Driver].
// New loads AWS configuration after merging its Options layers. NewFrom wraps an
// already configured native client without options or lifecycle ownership.
//
// Example:
//
//	driver, err := awsmail.New(ctx, {
//		Region: "eu-west-1",
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
package awsmail
