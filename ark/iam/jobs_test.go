package iam_test

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
	"arkoren.dev/core/service/database"
	"arkoren.dev/core/service/mail"
	"arkoren.dev/core/service/queue"

	"arkoren.dev/ark/iam"
	"arkoren.dev/ark/iam/account"
	"arkoren.dev/ark/iam/password"
)

// TestRegisterTakenAddressNotifiesTheOwner verifies registering a taken address
// answers like a new one and sends its owner a registration notice whose token
// resets the password, and that the notice is the only trace.
func TestRegisterTakenAddressNotifiesTheOwner(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		sys := newApp(t, db, instance, registering())
		fresh := sys.client.NewDevice().Post("/register", `{"email":"ada@example.com","password":"correct horse"}`)
		taken := sys.client.NewDevice().Post("/register", `{"email":"Ada@example.com","password":"another horse"}`)
		if fresh.Status != http.StatusAccepted || taken.Status != fresh.Status || taken.Body != fresh.Body {
			t.Fatalf("new = %d %q, taken = %d %q, want the same 202", fresh.Status, fresh.Body, taken.Status, taken.Body)
		}
		notice := sys.box.lastNotice(t)
		if notice.Address != "ada@example.com" || notice.Signed == "" {
			t.Fatalf("notice = %+v, want a token for the stored address", notice)
		}
		if reply := sys.client.NewDevice().Post("/password/reset", `{"token":"`+notice.Signed+`","password":"reset horse ok"}`); reply.Status != http.StatusNoContent {
			t.Fatalf("reset with the notice's token = %d %s", reply.Status, reply.Body)
		}
	})
}

// TestJobsSendResetForKnownUsersOnly verifies the worker the facade registers
// sends a reset email for a known user and nothing, without an error, for an
// unknown one, so a forgot request reveals nothing in the queue either.
func TestJobsSendResetForKnownUsersOnly(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		sys := newApp(t, db, instance, registering())
		register(t, sys.client, "ada@example.com")
		sys.client.NewDevice().Post("/password/forgot", `{"email":"ada@example.com"}`)
		sys.client.NewDevice().Post("/password/forgot", `{"email":"nobody@example.com"}`)
		if got := len(sys.box.dispatchedResets(t)); got != 2 {
			t.Fatalf("stored %d reset jobs, want 2: a forgot request stores one whether or not the user exists", got)
		}
		if resets, _ := sys.box.counts(t); resets != 1 {
			t.Fatalf("reset emails = %d, want 1: only the known user is sent one", resets)
		}
		sys.box.mail.AssertSentCount(t, 2) // the verification of the registration and the reset
	})
}

// TestDefaultEmailsCarryLinksThatWork verifies the default reset and
// verification emails go to the stored address with the page link and a signed
// value in its fragment, and that the value works.
func TestDefaultEmailsCarryLinksThatWork(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		sys := newAppWith(t, db, instance, wire{reset: true, verify: true, defaultEmail: true}, registering())
		register(t, sys.client, "ada@example.com")
		sys.client.NewDevice().Post("/password/forgot", `{"email":"ada@example.com"}`)
		sys.box.drain(t)
		sent := sys.box.mail.Sent()
		if len(sent) != 2 {
			t.Fatalf("sent %d emails, want a verification and a reset", len(sent))
		}
		for index, base := range []string{verifyPage, resetPage} {
			message := sent[index]
			if len(message.To()) != 1 || message.To()[0].Email != "ada@example.com" || message.Subject() == "" {
				t.Fatalf("email %d = to %v subject %q, want the stored address and a subject", index, message.To(), message.Subject())
			}
			fragment := linkFragment(t, message.TextBody(), base)
			if index == 0 {
				if reply := sys.client.Post("/email/verify", `{"token":"`+fragment+`"}`); reply.Status != http.StatusNoContent {
					t.Fatalf("verify with the emailed value = %d %s", reply.Status, reply.Body)
				}

				continue
			}
			if reply := sys.client.NewDevice().Post("/password/reset", `{"token":"`+fragment+`","password":"reset horse ok"}`); reply.Status != http.StatusNoContent {
				t.Fatalf("reset with the emailed value = %d %s", reply.Status, reply.Body)
			}
		}
	})
}

// linkFragment returns the decoded fragment of the link that starts with base in
// body, which is what a front end posts back as the token.
func linkFragment(t *testing.T, body, base string) string {
	t.Helper()

	_, after, found := strings.Cut(body, base+"#")
	if !found {
		t.Fatalf("body %q has no link to %s", body, base)
	}
	encoded := strings.Fields(after)[0]
	token, err := url.QueryUnescape(encoded)
	if err != nil {
		t.Fatalf("unescape %q: %v", encoded, err)
	}

	return token
}

// TestJobNamesCarryTheInstance verifies the jobs of a named instance are named
// after it and run on the queue "iam", so two instances share one consumer.
func TestJobNamesCarryTheInstance(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, _ string) {
		sys := newApp(t, db, "tenant_a", registering())
		register(t, sys.client, "ada@example.com")
		sys.client.NewDevice().Post("/password/forgot", `{"email":"ada@example.com"}`)
		var names []string
		for _, message := range sys.box.queue.Dispatched() {
			if message.Queue != iam.QueueName {
				t.Fatalf("job %s on queue %q, want %q", message.Name, message.Queue, iam.QueueName)
			}
			names = append(names, message.Name)
		}
		want := []string{"iam-email-verification-tenant-a", "iam-password-reset-tenant-a"}
		if !slices.Equal(names, want) {
			t.Fatalf("job names = %v, want %v", names, want)
		}
	})
}

// TestTwoInstancesShareOneConsumer verifies the jobs of two instances register
// on one consumer without a duplicate name.
func TestTwoInstancesShareOneConsumer(t *testing.T) {
	t.Parallel()

	box := newBox(t, both)
	first, err := construct(box, memoryDatabase(t), cache.New(memorycache.New()), verifying(), with({
		Instance: "one",
	}))
	if err != nil {
		t.Fatalf("first instance: %v", err)
	}
	second, err := iam.New(memoryDatabase(t), cache.New(memorycache.New()), {
		ClientIP: testClientIP,
		Queue:    box.dispatcher,
		Instance: "two",
		Directory: iam.NewDirectory({
			Verification: box.verification(),
		}),
	})
	if err != nil {
		t.Fatalf("second instance: %v", err)
	}
	if err := second.RegisterJobs(box.consumer); err != nil {
		t.Fatalf("RegisterJobs of a second instance = %v, want nil", err)
	}
	if err := first.RegisterJobs(box.consumer); !errors.Is(err, queue.ErrDuplicateName) {
		t.Fatalf("RegisterJobs twice for one instance = %v, want ErrDuplicateName", err)
	}
}

// TestRegisterJobsWithoutEmailFeaturesRegistersNothing verifies a facade with
// no reset and no verification handles no job.
func TestRegisterJobsWithoutEmailFeaturesRegistersNothing(t *testing.T) {
	t.Parallel()

	box := newBox(t, wire{})
	if _, err := construct(box, memoryDatabase(t), cache.New(memorycache.New())); err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := box.queue.Drain(testContext(t), box.consumer); !errors.Is(err, queue.ErrNoQueues) {
		t.Fatalf("Drain = %v, want ErrNoQueues: no job is registered", err)
	}
}

// TestResetWithoutQueueFailsConstruction verifies enabling password reset without
// Options.Queue is an invalid configuration, not a route that fails later.
func TestResetWithoutQueueFailsConstruction(t *testing.T) {
	t.Parallel()

	box := newBox(t, both)
	_, err := iam.New(memoryDatabase(t), cache.New(memorycache.New()), {
		ClientIP: testClientIP,
		Password: iam.NewPassword(hasher(), {
			Reset: password.NewReset(box.signer, box.mailer, resetPage),
		}),
	})
	if !errors.Is(err, iam.ErrInvalidConfig) {
		t.Fatalf("New = %v, want ErrInvalidConfig", err)
	}
}

// TestVerificationWithoutQueueFailsConstruction verifies enabling email
// verification without Options.Queue is an invalid configuration.
func TestVerificationWithoutQueueFailsConstruction(t *testing.T) {
	t.Parallel()

	box := newBox(t, both)
	_, err := iam.New(memoryDatabase(t), cache.New(memorycache.New()), {
		ClientIP: testClientIP,
		Directory: iam.NewDirectory({
			Verification: iam.NewVerification(box.signer, box.mailer, verifyPage),
		}),
	})
	if !errors.Is(err, iam.ErrInvalidConfig) {
		t.Fatalf("New = %v, want ErrInvalidConfig", err)
	}
}

// TestInvalidCustomEmailFailsPermanently verifies an email the
// mailer rejects as malformed settles the job as failed instead of retrying
// forever.
func TestInvalidCustomEmailFailsPermanently(t *testing.T) {
	t.Parallel()

	eachDatabase(t, func(t *testing.T, db *database.Database, instance string) {
		sys := newAppWith(t, db, instance, both, registering(), func(box *outbox) iam.Options {
			return {
				Directory: iam.NewDirectory({
					Verification: iam.NewVerification(box.signer, box.mailer, verifyPage, {
						Email: func(account.VerifyMessage, string) mail.Message {
							return mail.NewMessage({}, {})
						},
					}),
				}),
			}
		})
		register(t, sys.client, "ada@example.com")
		sys.box.drain(t)
		if got := len(sys.box.queue.Failed()); got != 1 {
			t.Fatalf("failed jobs = %d, want 1 permanent failure", got)
		}
		sys.box.mail.AssertNothingSent(t)
	})
}
