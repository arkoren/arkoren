package awssecret

import "github.com/aws/aws-sdk-go-v2/aws"

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When New receives several literals, each
// non-zero field of a later one replaces the earlier value (see [options.Merge]).
// [NewFrom] takes no options: the client it wraps already carries its own
// configuration, and operations always take explicit secret names.
//
// Formatting redacts Credentials to its type, but not Endpoint; keep secrets out
// of URLs. Credential providers remain shared native objects.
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
type Options struct {
	// Region selects the AWS region for secret operations. The default, empty,
	// follows the AWS default chain.
	//
	// Example:
	//
	//	record := awssecret.Options{
	//		Region: "eu-west-1",
	//	}
	//	_ = record.Region
	Region string

	// Endpoint overrides the AWS service endpoint when non-empty. The default,
	// empty, is the regular endpoint for Region. It does not contact the service.
	//
	// Example:
	//
	//	record := awssecret.Options{
	//		Endpoint: "http://localhost:4566",
	//	}
	//	_ = record.Endpoint
	Endpoint string

	// Credentials overrides the AWS default credential chain when non-nil. The
	// default, nil, uses the chain. The provider is shared, not copied.
	//
	// Example:
	//
	//	record := awssecret.Options{
	//		Credentials: provider,
	//	}
	//	_ = record.Credentials
	Credentials aws.CredentialsProvider
}
