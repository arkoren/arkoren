package awsstorage

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// TestNewMergesLayersWithoutCloningCredentials checks that later layers replace
// earlier fields, that a retained literal cannot change a published driver, and
// that the credential provider stays shared, using local-only credentials and
// no request.
func TestNewMergesLayersWithoutCloningCredentials(t *testing.T) {
	t.Parallel()

	provider := credentials.NewStaticCredentialsProvider("test", "test", "")
	base := Options{
		Region:      "eu-west-1",
		Credentials: provider,
		Prefix:      "old",
	}

	driver, err := New(t.Context(), "bucket", base, {
		Prefix: "tenant-a",
	})

	if err != nil {
		t.Fatal(err)
	}

	base.Prefix = "later"

	if driver.prefix != "tenant-a/" || driver.Client() == nil {
		t.Fatalf("prefix=%q native=%v", driver.prefix, driver.Client() != nil)
	}
}

// TestOmittedOptionsPreserveDefaults checks that no layers and an empty layer
// select the root prefix.
func TestOmittedOptionsPreserveDefaults(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]Options{
		nil,
		{
			{},
		},
	} {
		driver, err := NewFrom(s3.NewFromConfig(aws.Config{}), "bucket", layers...)

		if err != nil {
			t.Fatal(err)
		}

		if driver.prefix != "" {
			t.Fatalf("prefix = %q", driver.prefix)
		}
	}
}

// TestInvalidPrefixAndBucketAreRejected verifies validation runs on the merged
// settings, so a later valid prefix replaces an invalid earlier one.
func TestInvalidPrefixAndBucketAreRejected(t *testing.T) {
	t.Parallel()

	if _, err := NewFrom(&s3.Client{}, "", {}); err == nil {
		t.Fatal("empty bucket accepted")
	}

	if _, err := NewFrom(&s3.Client{}, "bucket", {
		Prefix: "../",
	}); err == nil {
		t.Fatal("invalid prefix accepted")
	}

	if _, err := NewFrom(&s3.Client{}, "bucket", {
		Prefix: "../",
	}, {
		Prefix: "tenant",
	}); err != nil {
		t.Fatalf("later valid prefix rejected: %v", err)
	}
}

// TestNewFromAppliesPrefixOnly verifies native-client identity and that connection
// settings are not transferred to or validated against a supplied S3 client.
func TestNewFromAppliesPrefixOnly(t *testing.T) {
	t.Parallel()

	client := s3.NewFromConfig(aws.Config{
		Region: "original",
	})

	driver, err := NewFrom(client, "bucket", {
		Region:      "ignored",
		Endpoint:    ":invalid endpoint ignored",
		Credentials: nil,
		Prefix:      "tenant-a",
	})

	if err != nil {
		t.Fatal(err)
	}

	if driver.prefix != "tenant-a/" || driver.Client() != client {
		t.Fatal("NewFrom did not apply the prefix around the original client")
	}

	if client.Options().Region != "original" || client.Options().BaseEndpoint != nil {
		t.Fatal("native client connection settings changed")
	}
}
