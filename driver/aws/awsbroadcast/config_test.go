package awsbroadcast

import (
	"log/slog"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"arkoren.dev/core/options"
)

// TestSQSLayersCopyRoutingAtPublication checks that later layers replace earlier
// fields (an invalid earlier batch size never reaches validation) and that
// neither the retained literal nor its routing map can change a driver.
func TestSQSLayersCopyRoutingAtPublication(t *testing.T) {
	t.Parallel()

	routes := map[string]string{"users.created": "original"}
	client := sqs.NewFromConfig(aws.Config{
		Region: "eu-west-1",
	})
	base := SQSOptions{
		Queues:      routes,
		MaxMessages: -1,
	}

	driver, err := NewSQSFrom(client, base, {
		MaxMessages: 5,
	})

	if err != nil {
		t.Fatal(err)
	}

	routes["users.created"] = "changed after construction"
	base.MaxMessages = 9

	if driver.queues["users.created"] != "original" || driver.maxMessages != 5 {
		t.Fatalf("routes=%v batch=%d", driver.queues, driver.maxMessages)
	}

	if driver.Client() != client {
		t.Fatal("native client was replaced")
	}
}

// TestSQSOmittedOptionsPreserveDefaults covers the omitted and empty forms
// without invoking AWS credential loading or making requests.
func TestSQSOmittedOptionsPreserveDefaults(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]SQSOptions{
		{
			{
				QueueURL: "queue",
			},
		},
		{
			{},
			{
				QueueURL: "queue",
			},
		},
	} {
		driver, err := newSQSFrom(new(fakeSQSClient), options.Merge(layers))

		if err != nil {
			t.Fatal(err)
		}

		if driver.waitTime != 20 || driver.maxMessages != 1 || driver.logger != slog.Default() {
			t.Fatal("defaults changed")
		}
	}
}
