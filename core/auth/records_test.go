package auth_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/http/session"
	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
)

// device logs subject in on a new session that presents agent, and returns the
// session and a request carrying it.
func device(t *testing.T, guard *auth.Guard, subject, agent string) (*session.Session, *http.Request) {
	t.Helper()

	current := newSession()
	r := sessionRequest(current)
	r.Header.Set("User-Agent", agent)
	r.RemoteAddr = "203.0.113.7:4711"
	begin(t, guard, r, subject)

	return current, r
}

// loginsOf lists the records of subject and fails the test on error.
func loginsOf(t *testing.T, guard *auth.Guard, subject string) []auth.LoginRecord {
	t.Helper()

	records, err := guard.LoginsOf(t.Context(), subject)

	if err != nil {
		t.Fatal(err)
	}

	return records
}

// TestLoginCreatesRecord verifies a login stores one record with the agent and
// the host of the remote address.
func TestLoginCreatesRecord(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	device(t, guard, "7", "Firefox")

	records := loginsOf(t, guard, "7")

	if len(records) != 1 || records[0].UserAgent != "Firefox" || records[0].IP != "203.0.113.7" || records[0].ID == "" || records[0].Current {
		t.Fatalf("records = %+v", records)
	}

	if records[0].CreatedAt.IsZero() || !records[0].SeenAt.Equal(records[0].CreatedAt) {
		t.Fatalf("times = %v %v", records[0].CreatedAt, records[0].SeenAt)
	}
}

// TestCompleteCreatesRecord verifies a login finished with a second factor
// creates its record at Complete, not at Begin.
func TestCompleteCreatesRecord(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t, withChecks(secondFactor(true, nil)))
	current := newSession()
	r := sessionRequest(current)

	if begin(t, guard, r, "7") {
		t.Fatal("login completed without second factor")
	}

	if len(loginsOf(t, guard, "7")) != 0 {
		t.Fatal("pending login has a record")
	}

	if err := challenge(guard, r, goodOTP); err != nil {
		t.Fatal(err)
	}

	if len(loginsOf(t, guard, "7")) != 1 {
		t.Fatal("completed login has no record")
	}

	if _, err := authenticate(guard, current); err != nil {
		t.Fatal(err)
	}
}

// TestLoginsMarksCurrent verifies Logins flags the request's own login only.
func TestLoginsMarksCurrent(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	_, first := device(t, guard, "7", "Firefox")
	device(t, guard, "7", "Safari")

	records, err := guard.Logins(first)

	if err != nil {
		t.Fatal(err)
	}

	if len(records) != 2 || !records[0].Current || records[1].Current || records[0].UserAgent != "Firefox" {
		t.Fatalf("records = %+v", records)
	}
}

// TestLoginsRequiresLogin verifies Logins and RevokeOthers need a logged-in
// session.
func TestLoginsRequiresLogin(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	r := sessionRequest(newSession())

	if _, err := guard.Logins(r); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("Logins: %v", err)
	}

	if err := guard.RevokeOthers(r); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("RevokeOthers: %v", err)
	}

	noSession, _ := http.NewRequest(http.MethodGet, "/", nil)

	if _, err := guard.Logins(noSession); !errors.Is(err, session.ErrNoSession) {
		t.Fatalf("no session: %v", err)
	}
}

// TestRevokedDeviceCannotManageDevices verifies a device whose record was
// revoked can neither list nor revoke the other devices.
func TestRevokedDeviceCannotManageDevices(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	_, revoked := device(t, guard, "7", "Firefox")
	second, _ := device(t, guard, "7", "Safari")

	if err := guard.Revoke(t.Context(), "7", loginsOf(t, guard, "7")[0].ID); err != nil {
		t.Fatal(err)
	}

	if _, err := guard.Logins(revoked); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("Logins: %v", err)
	}

	if err := guard.RevokeOthers(revoked); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("RevokeOthers: %v", err)
	}

	if _, err := authenticate(guard, second); err != nil {
		t.Fatalf("other device was revoked: %v", err)
	}
}

// TestRecordJSONMarksCurrent verifies Current is the only computed field that
// reaches JSON, and only when set.
func TestRecordJSONMarksCurrent(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	_, r := device(t, guard, "7", "Firefox")
	records, _ := guard.Logins(r)

	encoded, err := json.Marshal(records[0])

	if err != nil || !strings.Contains(string(encoded), `"current":true`) {
		t.Fatalf("encoded = %s, err = %v", encoded, err)
	}

	records[0].Current = false
	encoded, _ = json.Marshal(records[0])

	if strings.Contains(string(encoded), "current") {
		t.Fatalf("encoded = %s", encoded)
	}
}

// TestRevokedDeviceIsAnonymous verifies a revoked device is anonymous on its
// next request while the others keep working.
func TestRevokedDeviceIsAnonymous(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	first, _ := device(t, guard, "7", "Firefox")
	second, _ := device(t, guard, "7", "Safari")
	records := loginsOf(t, guard, "7")

	if err := guard.Revoke(t.Context(), "7", records[0].ID, "unknown"); err != nil {
		t.Fatal(err)
	}

	if _, err := authenticate(guard, first); !errors.Is(err, auth.ErrNoCredentials) {
		t.Fatalf("revoked device: %v", err)
	}

	if _, err := authenticate(guard, second); err != nil {
		t.Fatalf("other device: %v", err)
	}
}

// TestRevokeOthersKeepsCurrent verifies RevokeOthers leaves only the request's
// own login.
func TestRevokeOthersKeepsCurrent(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	first, firstRequest := device(t, guard, "7", "Firefox")
	second, _ := device(t, guard, "7", "Safari")

	if err := guard.RevokeOthers(firstRequest); err != nil {
		t.Fatal(err)
	}

	if _, err := authenticate(guard, first); err != nil {
		t.Fatal(err)
	}

	if _, err := authenticate(guard, second); !errors.Is(err, auth.ErrNoCredentials) {
		t.Fatalf("other device: %v", err)
	}
}

// TestRevokeAllLogsEveryDeviceOut verifies RevokeAll ends every login of the
// subject only, and that revoking an unknown subject is not an error.
func TestRevokeAllLogsEveryDeviceOut(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	first, _ := device(t, guard, "7", "Firefox")
	device(t, guard, "7", "Safari")
	other, _ := device(t, guard, "9", "Chrome")

	if err := guard.RevokeAll(t.Context(), "7"); err != nil {
		t.Fatal(err)
	}

	if _, err := authenticate(guard, first); !errors.Is(err, auth.ErrNoCredentials) {
		t.Fatalf("revoked device: %v", err)
	}

	if _, err := authenticate(guard, other); err != nil {
		t.Fatalf("other subject: %v", err)
	}

	if err := guard.Revoke(t.Context(), "nobody", "x"); err != nil {
		t.Fatal(err)
	}

	if err := guard.RevokeAll(t.Context(), "nobody"); err != nil {
		t.Fatal(err)
	}
}

// TestRecordsRejectInvalidSubject verifies the subject-taking methods validate
// their subject.
func TestRecordsRejectInvalidSubject(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)

	if _, err := guard.LoginsOf(t.Context(), ""); !errors.Is(err, auth.ErrInvalidSubject) {
		t.Fatalf("LoginsOf: %v", err)
	}

	if err := guard.Revoke(t.Context(), "a b", "x"); !errors.Is(err, auth.ErrInvalidSubject) {
		t.Fatalf("Revoke: %v", err)
	}

	if err := guard.RevokeAll(t.Context(), ""); !errors.Is(err, auth.ErrInvalidSubject) {
		t.Fatalf("RevokeAll: %v", err)
	}
}

// TestRotationKeepsRecord verifies the record ID survives session ID rotation.
func TestRotationKeepsRecord(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	current, r := device(t, guard, "7", "Firefox")
	before := loginsOf(t, guard, "7")[0].ID
	id := current.ID()

	if _, err := guard.Begin(r, "7", password); err != nil {
		t.Fatal(err)
	}

	records, err := guard.Logins(r)

	if current.ID() == id || err != nil || len(records) != 1 || records[0].ID != before || !records[0].Current {
		t.Fatalf("rotated = %v, records = %+v, err = %v", current.ID() != id, records, err)
	}

	if _, err := authenticate(guard, current); err != nil {
		t.Fatal(err)
	}
}

// TestLogoutRemovesRecord verifies Logout removes only the current record.
func TestLogoutRemovesRecord(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	_, first := device(t, guard, "7", "Firefox")
	second, _ := device(t, guard, "7", "Safari")

	if err := guard.Logout(first); err != nil {
		t.Fatal(err)
	}

	records := loginsOf(t, guard, "7")

	if len(records) != 1 || records[0].UserAgent != "Safari" {
		t.Fatalf("records = %+v", records)
	}

	if _, err := authenticate(guard, second); err != nil {
		t.Fatal(err)
	}
}

// TestLoginAgainReplacesRecord verifies logging in again on a session replaces
// its record instead of leaving a phantom device.
func TestLoginAgainReplacesRecord(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	_, r := device(t, guard, "7", "Firefox")
	begin(t, guard, r, "7")

	if records := loginsOf(t, guard, "7"); len(records) != 1 {
		t.Fatalf("records = %+v", records)
	}
}

// TestParkingLoginReleasesRecord verifies a logged-in session that starts a
// second-factor login for another subject loses its record.
func TestParkingLoginReleasesRecord(t *testing.T) {
	t.Parallel()

	provider, _ := newDirectory(t)
	store := cache.New(memorycache.New())
	plain, err := auth.NewGuard(provider, store)

	if err != nil {
		t.Fatal(err)
	}

	strict, err := auth.NewGuard(provider, store, withChecks(secondFactor(true, nil)))

	if err != nil {
		t.Fatal(err)
	}

	_, r := device(t, plain, "7", "Firefox")

	if begin(t, strict, r, "9") {
		t.Fatal("login completed without second factor")
	}

	if len(loginsOf(t, plain, "7")) != 0 {
		t.Fatal("record survived")
	}
}

// TestSeenAtIsThrottled verifies SeenAt is refreshed at most once per five
// minutes.
func TestSeenAtIsThrottled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		guard, _ := newGuard(t)
		current, _ := device(t, guard, "7", "Firefox")
		created := loginsOf(t, guard, "7")[0].SeenAt

		time.Sleep(4 * time.Minute)

		if _, err := authenticate(guard, current); err != nil {
			t.Fatal(err)
		}

		if seen := loginsOf(t, guard, "7")[0].SeenAt; !seen.Equal(created) {
			t.Fatalf("SeenAt changed to %v within five minutes", seen)
		}

		time.Sleep(2 * time.Minute)

		if _, err := authenticate(guard, current); err != nil {
			t.Fatal(err)
		}

		if seen := loginsOf(t, guard, "7")[0].SeenAt; !seen.Equal(created.Add(6 * time.Minute)) {
			t.Fatalf("SeenAt = %v, want %v", seen, created.Add(6*time.Minute))
		}
	})
}

// TestDisableDevicesStoresNoDeviceData verifies DisableDevices keeps no agent or
// address.
func TestDisableDevicesStoresNoDeviceData(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t, auth.GuardOptions{
		DisableDevices: true,
	})
	device(t, guard, "7", "Firefox")

	if records := loginsOf(t, guard, "7"); len(records) != 1 || records[0].UserAgent != "" || records[0].IP != "" {
		t.Fatalf("records = %+v", records)
	}
}

// TestUserAgentIsTruncated verifies a long agent is cut to 255 bytes without
// splitting a character.
func TestUserAgentIsTruncated(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	device(t, guard, "7", strings.Repeat("a", 254)+"é"+"tail")

	if agent := loginsOf(t, guard, "7")[0].UserAgent; agent != strings.Repeat("a", 254) {
		t.Fatalf("agent = %q (%d bytes)", agent, len(agent))
	}
}

// TestClientIPSetting verifies a custom address function replaces the default.
func TestClientIPSetting(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t, {
		ClientIP: func(r *http.Request) string { return r.Header.Get("X-Real-IP") },
	})

	current := newSession()
	r := sessionRequest(current)
	r.Header.Set("X-Real-IP", "198.51.100.2")
	begin(t, guard, r, "7")

	if ip := loginsOf(t, guard, "7")[0].IP; ip != "198.51.100.2" {
		t.Fatalf("ip = %q", ip)
	}
}

// TestMaxLoginsDropsOldest verifies the cap drops the oldest record, which logs
// that device out.
func TestMaxLoginsDropsOldest(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t, {
		MaxLogins: 2,
	})
	first, _ := device(t, guard, "7", "one")
	device(t, guard, "7", "two")
	third, _ := device(t, guard, "7", "three")

	records := loginsOf(t, guard, "7")

	if len(records) != 2 || records[0].UserAgent != "two" || records[1].UserAgent != "three" {
		t.Fatalf("records = %+v", records)
	}

	if _, err := authenticate(guard, first); !errors.Is(err, auth.ErrNoCredentials) {
		t.Fatalf("dropped device: %v", err)
	}

	if _, err := authenticate(guard, third); err != nil {
		t.Fatal(err)
	}
}

// TestConcurrentLoginsAreAllRecorded verifies no login is lost when many
// devices of one user log in at once.
func TestConcurrentLoginsAreAllRecorded(t *testing.T) {
	t.Parallel()

	const devices = 40

	guard, _ := newGuard(t, {
		MaxLogins: 100,
	})

	var wait sync.WaitGroup

	for range devices {
		wait.Go(func() {
			r := sessionRequest(newSession())

			if _, err := guard.Begin(r, "7", password); err != nil {
				t.Error(err)
			}
		})
	}

	wait.Wait()

	if records := loginsOf(t, guard, "7"); len(records) != devices {
		t.Fatalf("lost updates: %d of %d", len(records), devices)
	}
}

// TestRecordsExpireWithSessionLifetime verifies the record list lives for the
// configured session lifetime, and a device whose list expired is anonymous.
func TestRecordsExpireWithSessionLifetime(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		guard, _ := newGuard(t, {
			SessionLifetime: time.Hour,
		})
		current, _ := device(t, guard, "7", "Firefox")

		time.Sleep(59 * time.Minute)

		if len(loginsOf(t, guard, "7")) != 1 {
			t.Fatal("record expired early")
		}

		time.Sleep(2 * time.Minute)

		if len(loginsOf(t, guard, "7")) != 0 {
			t.Fatal("record outlived the lifetime")
		}

		if _, err := authenticate(guard, current); !errors.Is(err, auth.ErrNoCredentials) {
			t.Fatalf("authenticate: %v", err)
		}
	})
}

// TestExpiredRecordsAreHiddenAndPruned verifies a record older than the session
// lifetime disappears from every read and is removed from storage by the next
// write, while a younger record stays.
func TestExpiredRecordsAreHiddenAndPruned(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		provider, _ := newDirectory(t)
		store := cache.New(memorycache.New())
		guard, err := auth.NewGuard(provider, store, {
			SessionLifetime: time.Hour,
		})

		if err != nil {
			t.Fatal(err)
		}

		old, _ := device(t, guard, "7", "old")
		oldID := loginsOf(t, guard, "7")[0].ID

		time.Sleep(30 * time.Minute)

		young, youngRequest := device(t, guard, "7", "young")

		// The entry's TTL restarts with each write, so only the age of the record
		// can remove the old one.
		time.Sleep(40 * time.Minute)

		stored, err := store.Driver().Get(t.Context(), "arkoren:auth:logins:7")

		if err != nil || !strings.Contains(string(stored), oldID) {
			t.Fatalf("old record is not stored before pruning: %s, %v", stored, err)
		}

		records, err := guard.Logins(youngRequest)

		if err != nil || len(records) != 1 || records[0].UserAgent != "young" {
			t.Fatalf("Logins = %+v, %v", records, err)
		}

		if len(loginsOf(t, guard, "7")) != 1 {
			t.Fatal("LoginsOf lists the expired record")
		}

		if _, err := authenticate(guard, old); !errors.Is(err, auth.ErrNoCredentials) {
			t.Fatalf("expired device: %v", err)
		}

		if _, err := authenticate(guard, young); err != nil {
			t.Fatalf("live device: %v", err)
		}

		if err := guard.Revoke(t.Context(), "7", "unknown"); err != nil {
			t.Fatal(err)
		}

		stored, err = store.Driver().Get(t.Context(), "arkoren:auth:logins:7")

		if err != nil || strings.Contains(string(stored), oldID) || !strings.Contains(string(stored), "young") {
			t.Fatalf("stored after write = %s, %v", stored, err)
		}
	})
}

// TestForgetRevokesAllLogins verifies forgetting a user ends their sessions.
func TestForgetRevokesAllLogins(t *testing.T) {
	t.Parallel()

	provider, _ := newDirectory(t)
	guard, err := auth.NewGuard(provider, cache.New(memorycache.New()))

	if err != nil {
		t.Fatal(err)
	}

	current, _ := device(t, guard, "7", "Firefox")

	if err := provider.Forget(t.Context(), "7"); err != nil {
		t.Fatal(err)
	}

	if _, err := authenticate(guard, current); !errors.Is(err, auth.ErrNoCredentials) {
		t.Fatalf("authenticate: %v", err)
	}
}

// TestLegacySessionWithoutRecordIsAnonymous verifies a session record without a
// login ID, as written before login records, is anonymous.
func TestLegacySessionWithoutRecordIsAnonymous(t *testing.T) {
	t.Parallel()

	guard, _ := newGuard(t)
	current := session.New(time.Now().Add(time.Hour), map[string]any{
		"arkoren:auth:session": map[string]any{"subject": "7", "version": "x"},
	})

	if _, err := authenticate(guard, current); !errors.Is(err, auth.ErrNoCredentials) {
		t.Fatalf("authenticate: %v", err)
	}
}

// brokenStore is a cache driver whose reads fail.
type brokenStore struct {
	cache.Driver
}

// Get always fails.
func (brokenStore) Get(context.Context, string) ([]byte, error) {
	return nil, errors.New("down")
}

// TestAuthenticatorPassesStoreErrors verifies a failing store is an error, not
// an anonymous request.
func TestAuthenticatorPassesStoreErrors(t *testing.T) {
	t.Parallel()

	provider, _ := newDirectory(t)
	store := cache.New(memorycache.New())
	guard, err := auth.NewGuard(provider, store)

	if err != nil {
		t.Fatal(err)
	}

	current, _ := device(t, guard, "7", "Firefox")

	broken, err := auth.NewGuard(provider, cache.New(brokenStore{memorycache.New()}))

	if err != nil {
		t.Fatal(err)
	}

	if _, err := authenticate(broken, current); err == nil || errors.Is(err, auth.ErrNoCredentials) {
		t.Fatalf("authenticate: %v", err)
	}
}

// TestNewGuardRejectsInvalidRecordSettings verifies unusable record settings are
// construction errors.
func TestNewGuardRejectsInvalidRecordSettings(t *testing.T) {
	t.Parallel()

	provider, _ := newDirectory(t)
	store := cache.New(memorycache.New())

	for _, layer := range []auth.GuardOptions{
		{
			MaxLogins: -1,
		},
		{
			SessionLifetime: -1,
		},
	} {
		if guard, err := auth.NewGuard(provider, store, layer); err == nil || guard != nil {
			t.Errorf("guard = %v, err = %v", guard, err)
		}
	}
}

// TestNewGuardZeroRecordSettingsAreDefaults verifies that zero MaxLogins,
// SessionLifetime and a nil ClientIP select the defaults instead of failing.
func TestNewGuardZeroRecordSettingsAreDefaults(t *testing.T) {
	t.Parallel()

	provider, _ := newDirectory(t)

	guard, err := auth.NewGuard(provider, cache.New(memorycache.New()), {})

	if err != nil || guard == nil {
		t.Fatalf("guard = %v, err = %v", guard, err)
	}
}
