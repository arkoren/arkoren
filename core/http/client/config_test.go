package client

import (
	"net/http"
	"testing"
	"time"
)

// TestTransportAttemptsDefaults checks the meaning of omitted, zero, -1 and
// other negative attempt counts: only exactly -1 disables retries.
func TestTransportAttemptsDefaults(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		layers []Options
		want   int
	}{
		"omitted": {
			nil,
			defaultAttempts,
		},
		"zero": {
			[]Options{{
				Attempts: 0,
			}},
			defaultAttempts,
		},
		"minus 1": {
			[]Options{{
				Attempts: -1,
			}},
			-1,
		},
		"minus 2": {
			[]Options{{
				Attempts: -2,
			}},
			defaultAttempts,
		},
		"set": {
			[]Options{{
				Attempts: 5,
			}},
			5,
		},
		"later": {
			[]Options{{
				Attempts: 5,
			}, {
				Attempts: 2,
			}},
			2,
		},
	}

	for name, tc := range cases {
		transport, ok := Transport(nil, tc.layers...).(*retryTransport)

		if !ok {
			t.Fatalf("%s: unexpected transport type", name)
		}

		if transport.config.Attempts != tc.want {
			t.Errorf("%s: attempts = %d, want %d", name, transport.config.Attempts, tc.want)
		}
	}
}

// TestTransportAttemptTimeoutNonpositiveSetsNone checks that zero and negative
// timeouts never become a bound, while a positive one is kept.
func TestTransportAttemptTimeoutNonpositiveSetsNone(t *testing.T) {
	t.Parallel()

	for _, timeout := range []time.Duration{0, -1, -time.Hour} {
		transport := Transport(http.DefaultTransport, Options{
			AttemptTimeout: timeout,
		}).(*retryTransport)

		if transport.config.AttemptTimeout != 0 {
			t.Errorf("timeout %v became %v", timeout, transport.config.AttemptTimeout)
		}
	}

	transport := Transport(http.DefaultTransport, Options{
		AttemptTimeout: time.Second,
	}).(*retryTransport)

	if transport.config.AttemptTimeout != time.Second {
		t.Fatalf("timeout = %v, want 1s", transport.config.AttemptTimeout)
	}
}
