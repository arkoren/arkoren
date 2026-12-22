// Package awssecret provides an AWS Secrets Manager [secret.Driver]. Missing
// secrets return [secret.ErrNotFound].
// New loads AWS configuration after merging its Options layers; native providers
// remain shared. NewFrom has no options and leaves its native client's ownership with the caller. Valid
// UTF-8 payloads are written as SecretString and other bytes as SecretBinary;
// reads accept either, so text and binary values both round-trip.
//
// Example:
//
//	driver, err := awssecret.New(ctx, {
//		Region: "eu-west-1",
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
package awssecret
