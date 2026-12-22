package requestlog_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"arkoren.dev/core/http/middleware/requestlog"
	"arkoren.dev/core/http/router"
)

// TestLaterLoggerReplacesEarlier checks that the last non-nil logger receives
// the record and an unset later literal keeps the earlier logger.
func TestLaterLoggerReplacesEarlier(t *testing.T) {
	t.Parallel()

	var first, second bytes.Buffer
	handler := router.Handler(requestlog.Middleware({
		Logger: slog.New(slog.NewTextHandler(&first, nil)),
	}, {
		Logger: slog.New(slog.NewTextHandler(&second, nil)),
	}, {})(func(http.ResponseWriter, *http.Request) error {
		return errors.New("boom")
	}))

	handler.Record(httptest.NewRequest(http.MethodGet, "/", nil))

	if first.Len() != 0 || second.Len() == 0 {
		t.Fatalf("first = %d bytes, second = %d bytes", first.Len(), second.Len())
	}
}
