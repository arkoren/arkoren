package push_test

import (
	"testing"

	"arkoren.dev/core/service/push"
	"arkoren.dev/core/service/push/pushtest"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

func TestSenderLaterLiteralReplacesTelemetry(t *testing.T) {
	t.Parallel()

	traces := telemetrytest.New()
	sender := push.New(pushtest.New(), {
		Telemetry: telemetry.New(nil),
	}, {
		Telemetry: traces.Telemetry(t),
	})

	if _, err := sender.Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
	}); err != nil {
		t.Fatal(err)
	}

	traces.AssertSpanCount(t, 1)
}
