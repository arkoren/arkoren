package awsstorage

import "github.com/aws/aws-sdk-go-v2/aws"

// Options configures [New] and [NewFrom]. Every field is optional and its zero
// value selects the default documented on the field. When a constructor receives
// several literals, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]). The bucket is required and passed positionally.
//
// [NewFrom] applies only Prefix: the client it wraps already carries its region,
// endpoint and credentials. Formatting redacts Credentials to its type, but not
// Endpoint or Prefix; do not store secrets in those strings.
//
// Example:
//
//	store, err := awsstorage.New(ctx, "uploads", {
//		Region: "eu-west-1",
//		Prefix: "tenant-a",
//	})
//	if err != nil {
//		return err
//	}
//	_ = store
type Options struct {
	// Region selects the AWS region for requests. The default, empty, is the
	// region resolved by the AWS default configuration chain.
	//
	// Example:
	//
	//	record := awsstorage.Options{
	//		Region: "eu-west-1",
	//	}
	//	_ = record.Region
	Region string

	// Endpoint overrides the AWS service endpoint and enables path-style
	// addressing. The default, empty, is the regular AWS endpoint for Region.
	//
	// Example:
	//
	//	record := awsstorage.Options{
	//		Endpoint: "http://localhost:9000",
	//	}
	//	_ = record.Endpoint
	Endpoint string

	// Prefix scopes logical object keys within the bucket. The default, empty,
	// stores keys at the bucket root. It must be a valid storage prefix; a
	// trailing slash is added when missing. Object keys and presigned URLs
	// therefore address the same physical keys as before.
	//
	// Example:
	//
	//	record := awsstorage.Options{
	//		Prefix: "tenant-a",
	//	}
	//	_ = record.Prefix
	Prefix string

	// Credentials provides request credentials when the default chain is
	// unsuitable. The default, nil, uses the AWS default credential chain. The
	// provider is shared, not copied.
	//
	// Example:
	//
	//	record := awsstorage.Options{
	//		Credentials: provider,
	//	}
	//	_ = record.Credentials
	Credentials aws.CredentialsProvider
}
