package authtest

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/options"
)

// defaultTimeout bounds the context of each subtest unless [Options.Timeout]
// overrides it.
const defaultTimeout = 30 * time.Second

const (
	// foundSubject names the enabled fixture user.
	foundSubject = "1"

	// disabledSubject names the disabled fixture user.
	disabledSubject = "2"

	// missingSubject is a valid subject no fixture defines.
	missingSubject = "3"
)

// User is a fixture the suite asks a driver under test to contain.
//
// Example:
//
//	authtest.User{Subject: "1", Version: "v1", Claims: map[string]any{"role": "admin"}}
type User struct {
	// Subject identifies the user. Fixture subjects are decimal digits.
	Subject string

	// Version must come back as [auth.UserRecord.Version].
	Version string

	// Claims must come back as [auth.UserRecord.Claims].
	Claims map[string]any

	// Disabled users must make Find return [auth.ErrUserDisabled].
	Disabled bool
}

// Options configures [Run] and [RunUserDriver]. Every field is optional. When a
// suite receives several literals, each non-zero field of a later one replaces
// the earlier value (see [options.Merge]). A suite ignores the fields it does
// not use: Timeout only affects [RunUserDriver], the other two only [Run].
//
// Example:
//
//	authtest.RunUserDriver(t, newDriver, {
//		Timeout: time.Minute,
//	})
type Options struct {
	// Timeout bounds every subtest's context, for slow remote drivers. Zero or
	// negative keeps the default of 30 seconds.
	//
	// Example:
	//
	//	authtest.RunUserDriver(t, newDriver, {
	//		Timeout: time.Minute,
	//	})
	Timeout time.Duration

	// Invalid creates a request carrying credentials the authenticator rejects,
	// such as an expired or forged token. It enables the checks that rejected
	// credentials yield [auth.ErrUnauthenticated] and stop the request. Nil, the
	// default, skips them, as for authenticators without a notion of invalid
	// credentials such as [auth.Guard.Authenticator].
	//
	// Example:
	//
	//	authtest.Run(t, authenticate, anonymousRequest, validRequest, {
	//		Invalid: forgedRequest,
	//	})
	Invalid func(t *testing.T) *http.Request

	// Identity checks the [auth.Identity] resolved from the valid request, for
	// example by comparing its subject. Nil, the default, runs no extra check.
	//
	// Example:
	//
	//	authtest.Run(t, authenticate, anonymousRequest, validRequest, {
	//		Identity: func(t *testing.T, identity auth.Identity) {
	//			if identity.Subject() != "42" {
	//				t.Fatalf("subject = %q", identity.Subject())
	//			}
	//		},
	//	})
	Identity func(t *testing.T, identity auth.Identity)
}

// RunUserDriver executes the conformance suite against drivers returned by
// newDriver. newDriver is called once per subtest with the fixtures the driver
// must contain (one enabled user with a version and claims, one disabled user)
// and registers any cleanup on t. The suite reports every deviation with
// t.Errorf or t.Fatalf in a subtest named after the behavior.
//
// Example:
//
//	func TestMemoryDriver(t *testing.T) {
//		authtest.RunUserDriver(t, func(t *testing.T, users []authtest.User) auth.UserDriver {
//			driver := memoryauth.New()
//			for _, user := range users {
//				_ = driver.Put(auth.UserRecord{Subject: user.Subject, Version: user.Version, Claims: user.Claims})
//				if user.Disabled {
//					_ = driver.Disable(user.Subject)
//				}
//			}
//			return driver
//		})
//	}
func RunUserDriver(t *testing.T, newDriver func(t *testing.T, users []User) auth.UserDriver, layers ...Options) {
	t.Helper()

	settings := options.Merge(layers)
	timeout := settings.Timeout

	if timeout <= 0 {
		timeout = defaultTimeout
	}

	claims := map[string]any{"role": "admin"}
	fixtures := []User{
		{
			Subject: foundSubject,
			Version: "v7",
			Claims:  claims,
		},
		{
			Subject:  disabledSubject,
			Version:  "v1",
			Disabled: true,
		},
	}

	run := func(name string, test func(t *testing.T, driver auth.UserDriver)) {
		t.Run(name, func(t *testing.T) {
			driver := newDriver(t, fixtures)

			test(t, driver)
		})
	}

	find := func(t *testing.T, driver auth.UserDriver, subject string) (auth.UserRecord, error) {
		t.Helper()

		ctx, cancel := context.WithTimeout(t.Context(), timeout)
		defer cancel()

		return driver.Find(ctx, subject)
	}

	run("Found", func(t *testing.T, driver auth.UserDriver) {
		record, err := find(t, driver, foundSubject)

		if err != nil {
			t.Fatalf("Find(%q) = %v", foundSubject, err)
		}

		if record.Subject != foundSubject {
			t.Errorf("Subject = %q, want %q", record.Subject, foundSubject)
		}
	})

	run("VersionPassthrough", func(t *testing.T, driver auth.UserDriver) {
		record, err := find(t, driver, foundSubject)

		if err != nil || record.Version != "v7" {
			t.Fatalf("Find(%q) = version %q, %v, want v7", foundSubject, record.Version, err)
		}
	})

	run("ClaimsPassthrough", func(t *testing.T, driver auth.UserDriver) {
		record, err := find(t, driver, foundSubject)

		if err != nil || !maps.Equal(record.Claims, claims) {
			t.Fatalf("Find(%q) = claims %v, %v, want %v", foundSubject, record.Claims, err, claims)
		}
	})

	run("NotFound", func(t *testing.T, driver auth.UserDriver) {
		if _, err := find(t, driver, missingSubject); !errors.Is(err, auth.ErrUserNotFound) {
			t.Errorf("Find(%q) error = %v, want ErrUserNotFound", missingSubject, err)
		}
	})

	run("Disabled", func(t *testing.T, driver auth.UserDriver) {
		_, err := find(t, driver, disabledSubject)

		if !errors.Is(err, auth.ErrUserDisabled) || errors.Is(err, auth.ErrUserNotFound) {
			t.Errorf("Find(%q) error = %v, want ErrUserDisabled only", disabledSubject, err)
		}
	})

	run("InvalidSubject", func(t *testing.T, driver auth.UserDriver) {
		for _, subject := range []string{"", strings.Repeat("1", 256), "1 2", "1\x7f", "é1"} {
			if _, err := find(t, driver, subject); !errors.Is(err, auth.ErrInvalidSubject) || errors.Is(err, auth.ErrUserNotFound) {
				t.Errorf("Find(%q) error = %v, want ErrInvalidSubject only", subject, err)
			}
		}
	})
}

// authenticatorSuite holds the settings and request factories of one [Run].
type authenticatorSuite struct {
	// settings are the merged [Options] of this run.
	settings Options

	// authenticate is the authenticator under test.
	authenticate auth.Authenticator

	// newAnonymous creates a request without credentials.
	newAnonymous func(t *testing.T) *http.Request

	// newValid creates a request with valid credentials.
	newValid func(t *testing.T) *http.Request
}

// Run checks that authenticate follows the [auth.Authenticator] contract:
// a request without credentials yields [auth.ErrNoCredentials] and passes
// [auth.Middleware] anonymously, a request with valid credentials yields an
// identity that the middleware stores in the context, and, with [Options.Invalid],
// rejected credentials yield [auth.ErrUnauthenticated] and stop the request.
//
// newAnonymous and newValid are called once per subtest; each request must
// carry whatever context the authenticator reads, such as a session.
//
// Example:
//
//	func TestBearer(t *testing.T) {
//		authenticate := auth.Bearer(verify)
//		authtest.Run(t, authenticate, anonymousRequest, validRequest, {
//			Invalid: forgedRequest,
//		})
//	}
func Run(t *testing.T, authenticate auth.Authenticator, newAnonymous, newValid func(t *testing.T) *http.Request, layers ...Options) {
	suite := &authenticatorSuite{
		settings:     options.Merge(layers),
		authenticate: authenticate,
		newAnonymous: newAnonymous,
		newValid:     newValid,
	}

	t.Run("AnonymousHasNoCredentials", suite.testAnonymousHasNoCredentials)
	t.Run("AnonymousPassesMiddleware", suite.testAnonymousPassesMiddleware)
	t.Run("ValidResolvesIdentity", suite.testValidResolvesIdentity)
	t.Run("ValidStoresIdentity", suite.testValidStoresIdentity)
	t.Run("InvalidIsUnauthenticated", suite.testInvalidIsUnauthenticated)
	t.Run("InvalidStopsMiddleware", suite.testInvalidStopsMiddleware)
}

// serve runs request through [auth.Middleware] with the authenticator under
// test. It reports whether the next handler ran, whether that handler saw an
// identity, and the middleware's error.
func (suite *authenticatorSuite) serve(request *http.Request) (called, hasIdentity bool, err error) {
	handler := auth.Middleware(suite.authenticate)(func(_ http.ResponseWriter, r *http.Request) error {
		called = true
		_, hasIdentity = auth.FromContext(r.Context())

		return nil
	})

	err = handler(httptest.NewRecorder(), request)

	return called, hasIdentity, err
}

// testAnonymousHasNoCredentials verifies a request without credentials yields
// auth.ErrNoCredentials, so the next authenticator may try.
func (suite *authenticatorSuite) testAnonymousHasNoCredentials(t *testing.T) {
	if _, err := suite.authenticate(suite.newAnonymous(t)); !errors.Is(err, auth.ErrNoCredentials) {
		t.Fatalf("authenticate() error = %v, want ErrNoCredentials", err)
	}
}

// testAnonymousPassesMiddleware verifies the middleware lets a request
// without credentials through without an identity.
func (suite *authenticatorSuite) testAnonymousPassesMiddleware(t *testing.T) {
	called, hasIdentity, err := suite.serve(suite.newAnonymous(t))

	if err != nil || !called || hasIdentity {
		t.Fatalf("Middleware: error = %v, called = %v, identity = %v; want nil, true, false", err, called, hasIdentity)
	}
}

// testValidResolvesIdentity verifies a request with valid credentials yields an
// identity and no error.
func (suite *authenticatorSuite) testValidResolvesIdentity(t *testing.T) {
	identity, err := suite.authenticate(suite.newValid(t))

	if err != nil {
		t.Fatalf("authenticate() error = %v", err)
	}

	if suite.settings.Identity != nil {
		suite.settings.Identity(t, identity)
	}
}

// testValidStoresIdentity verifies the middleware stores the identity of a
// valid request in the context.
func (suite *authenticatorSuite) testValidStoresIdentity(t *testing.T) {
	called, hasIdentity, err := suite.serve(suite.newValid(t))

	if err != nil || !called || !hasIdentity {
		t.Fatalf("Middleware: error = %v, called = %v, identity = %v; want nil, true, true", err, called, hasIdentity)
	}
}

// testInvalidIsUnauthenticated verifies rejected credentials yield
// auth.ErrUnauthenticated, which renders as 401.
func (suite *authenticatorSuite) testInvalidIsUnauthenticated(t *testing.T) {
	if suite.settings.Invalid == nil {
		t.Skip("no invalid request; set Options.Invalid")
	}

	if _, err := suite.authenticate(suite.settings.Invalid(t)); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("authenticate() error = %v, want ErrUnauthenticated", err)
	}
}

// testInvalidStopsMiddleware verifies the middleware returns the error of
// rejected credentials and does not call the next handler.
func (suite *authenticatorSuite) testInvalidStopsMiddleware(t *testing.T) {
	if suite.settings.Invalid == nil {
		t.Skip("no invalid request; set Options.Invalid")
	}

	called, _, err := suite.serve(suite.settings.Invalid(t))

	if err == nil || called {
		t.Fatalf("Middleware: error = %v, called = %v; want an error and false", err, called)
	}
}
