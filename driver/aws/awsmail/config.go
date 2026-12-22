package awsmail

// Options configures [New]. Its zero value selects every default, and when New
// receives several literals each non-zero field of a later one replaces the
// earlier value (see [options.Merge]). [NewFrom] takes no options: the client it
// wraps already carries its own region and credentials.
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
type Options struct {
	// Region selects the AWS region. The default, empty, uses the AWS default
	// chain (environment, shared configuration, instance metadata). It is
	// applied while the AWS configuration loads, before any request is sent.
	//
	// Example:
	//
	//	record := awsmail.Options{
	//		Region: "eu-west-1",
	//	}
	//	_ = record.Region
	Region string
}
