package iam_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/auth/gate"
	"arkoren.dev/core/http/link"
	"arkoren.dev/core/http/middleware/ratelimit"
	"arkoren.dev/core/http/response"
	"arkoren.dev/core/http/router"
	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
	"arkoren.dev/core/service/crypto"
	"arkoren.dev/core/service/database"
	"arkoren.dev/core/service/hash"
	"arkoren.dev/core/service/mail"
	"arkoren.dev/core/service/mail/mailtest"
	"arkoren.dev/core/service/queue"
	"arkoren.dev/core/service/queue/queuetest"
	"arkoren.dev/driver/aes/aescrypto"
	"arkoren.dev/driver/bcrypt/bcrypthash"
	"arkoren.dev/foundation/key"
	"arkoren.dev/foundation/totp"

	"arkoren.dev/ark/iam"
	"arkoren.dev/ark/iam/account"
	"arkoren.dev/ark/iam/internal/apptest"
	"arkoren.dev/ark/iam/password"
)

// wire says which email features of the facade the harness configures.
type wire struct {
	// reset configures a password reset where [registering] is used.
	reset bool

	// verify configures email verification of the directory, which the built-in users
	// need and the application's own users cannot have.
	verify bool

	// defaultEmail leaves the emails of reset and verification at their default
	// wording instead of the recording functions of the outbox, so a test can
	// read what the module really sends from the mailer's fake.
	defaultEmail bool
}

// both is the usual harness: reset and verification, as an application that
// sends every email would configure them.
var both = wire{reset: true, verify: true}

// Pages of the application that the links of the emails open.
const (
	resetPage  = "https://app.example.com/reset-password"
	verifyPage = "https://app.example.com/verify-email"
)

// outbox collects what the facade stores on its queue and sends through its
// mailer. Messages are sent when a test drains the queue, as a worker would run
// them later; the accessors drain first, so the tests read as if the work were
// synchronous. The custom email functions record the messages they write, which
// gives the tests the signed values without parsing the default wording.
type outbox struct {
	mu            sync.Mutex
	identity      *iam.IAM
	signer        *link.Signer
	wire          wire
	queue         *queuetest.Fake
	dispatcher    *queue.Dispatcher
	consumer      *queue.Consumer
	mail          *mailtest.Fake
	mailer        *mail.Mailer
	resets        []password.ResetMessage
	verifications []account.VerifyMessage
}

// layer builds one literal of facade settings once the outbox of the facade
// exists, so settings that need the outbox's signer, mailer or queue (a reset
// or a verification) can be written before the facade is constructed. A test
// passes layers after the harness's own; as with every option literal, a later
// layer replaces a whole part of an earlier one, so a test that gives its own
// Directory also gives the verification it needs.
type layer func(box *outbox) iam.Options

// with returns the layer that is settings, for settings that need no outbox.
func with(settings iam.Options) layer {
	return func(*outbox) iam.Options {
		return settings
	}
}

// newSigner returns a link signer over a fresh key: relative when origin is
// empty, otherwise absolute under origin.
func newSigner(t *testing.T, origin string) *link.Signer {
	t.Helper()

	secret, err := key.GenerateShared()
	if err != nil {
		t.Fatalf("GenerateShared: %v", err)
	}
	ring, err := key.NewRing(secret)
	if err != nil {
		t.Fatalf("NewRing: %v", err)
	}
	signer, err := link.New(ring, {
		Origin: origin,
	})
	if err != nil {
		t.Fatalf("link.New: %v", err)
	}

	return signer
}

// newMailer returns a mailer over a recording fake with a default sender.
func newMailer(fake *mailtest.Fake) *mail.Mailer {
	return mail.New(fake, {
		From: {
			Email: "noreply@example.com",
		},
	})
}

// newBox returns an outbox with a relative signer, an in-memory queue and a
// recording mailer.
func newBox(t *testing.T, w wire) *outbox {
	t.Helper()

	fake := queuetest.New()
	sent := mailtest.New()

	return &outbox{
		signer:     newSigner(t, ""),
		wire:       w,
		queue:      fake,
		dispatcher: queue.NewDispatcher(fake),
		consumer:   queue.NewConsumer(fake),
		mail:       sent,
		mailer:     newMailer(sent),
	}
}

// construct runs iam.New for box, with the layers built from it after the
// client address and queue of the harness, and registers the module's jobs on
// the box's consumer.
func construct(box *outbox, db *database.Database, store *cache.Cache, configure ...layer) (*iam.IAM, error) {
	layers := []iam.Options{
		{
			ClientIP: testClientIP,
			Queue:    box.dispatcher,
		},
	}
	for _, build := range configure {
		layers = append(layers, build(box))
	}
	identity, err := iam.New(db, store, layers...)
	box.identity = identity
	if err != nil {
		return nil, err
	}

	return identity, identity.RegisterJobs(box.consumer)
}

// drain runs the stored jobs through the module's handlers, which sends the
// emails. A box without email features handles no job and has nothing to run.
func (box *outbox) drain(t *testing.T) {
	t.Helper()

	if err := box.queue.Drain(testContext(t), box.consumer); err != nil && !errors.Is(err, queue.ErrNoQueues) {
		t.Fatalf("drain: %v", err)
	}
}

// resetEmail records message and writes the email of a password reset.
func (box *outbox) resetEmail(message password.ResetMessage, href string) mail.Message {
	box.mu.Lock()
	defer box.mu.Unlock()

	box.resets = append(box.resets, message)

	return emailTo(message.Address, href)
}

// verifyEmail records message and writes the email of an email verification.
func (box *outbox) verifyEmail(message account.VerifyMessage, href string) mail.Message {
	box.mu.Lock()
	defer box.mu.Unlock()

	box.verifications = append(box.verifications, message)

	return emailTo(message.Address, href)
}

// emailTo returns a minimal email to address whose body is text.
func emailTo(address, text string) mail.Message {
	return mail.NewMessage({
		To: {
			{
				Email: address,
			},
		},
	}, {
		Text: text,
	})
}

// dispatchedResets returns the reset requests stored on the queue so far, in
// order, whether or not a worker ran them.
func (box *outbox) dispatchedResets(t *testing.T) []password.ResetRequest {
	t.Helper()

	return dispatched[password.ResetRequest](t, box, "iam-password-reset")
}

// dispatchedVerifies returns the verification requests stored on the queue so
// far, in order, whether or not a worker ran them.
func (box *outbox) dispatchedVerifies(t *testing.T) []account.VerifyRequest {
	t.Helper()

	return dispatched[account.VerifyRequest](t, box, "iam-email-verification")
}

// dispatched decodes the payloads of the jobs stored under name, with or without
// an instance suffix.
func dispatched[T any](t *testing.T, box *outbox, name string) []T {
	t.Helper()

	var payloads []T
	for _, message := range box.queue.Dispatched() {
		if !strings.HasPrefix(message.Name, name) {
			continue
		}
		var payload T
		if err := json.Unmarshal(message.Payload, &payload); err != nil {
			t.Fatalf("decode %s payload %s: %v", name, message.Payload, err)
		}
		payloads = append(payloads, payload)
	}

	return payloads
}

// lastReset returns the newest reset message that is not a registration
// notice, failing the test when there is none.
func (box *outbox) lastReset(t *testing.T) password.ResetMessage {
	t.Helper()

	return box.lastResetWhere(t, false)
}

// lastNotice returns the newest registration notice, failing the test when
// there is none.
func (box *outbox) lastNotice(t *testing.T) password.ResetMessage {
	t.Helper()

	return box.lastResetWhere(t, true)
}

// lastResetWhere returns the newest reset message whose Notice is notice.
func (box *outbox) lastResetWhere(t *testing.T, notice bool) password.ResetMessage {
	t.Helper()

	box.drain(t)
	box.mu.Lock()
	defer box.mu.Unlock()

	for i := len(box.resets) - 1; i >= 0; i-- {
		if box.resets[i].Notice == notice {
			return box.resets[i]
		}
	}
	t.Fatalf("no reset message with notice=%t was delivered", notice)

	return password.ResetMessage{}
}

// lastVerify returns the newest verification message, failing the test when
// there is none.
func (box *outbox) lastVerify(t *testing.T) account.VerifyMessage {
	t.Helper()

	box.drain(t)
	box.mu.Lock()
	defer box.mu.Unlock()

	if len(box.verifications) == 0 {
		t.Fatal("no verification message was delivered")
	}

	return box.verifications[len(box.verifications)-1]
}

// counts returns how many reset and verification messages were delivered.
func (box *outbox) counts(t *testing.T) (resets, verifications int) {
	t.Helper()

	box.drain(t)
	box.mu.Lock()
	defer box.mu.Unlock()

	return len(box.resets), len(box.verifications)
}

// registering returns the layer that enables the password part with POST
// /register, which is off by default, and the forgotten-password recovery of the
// outbox when its wiring asks for it. extra literals are layered over the part.
func registering(extra ...password.Options) layer {
	return func(box *outbox) iam.Options {
		base := password.Options{
			Registration: true,
		}
		if box.wire.reset {
			base.Reset = box.reset()
		}

		return iam.Options{
			Password: iam.NewPassword(hasher(), append([]password.Options{base}, extra...)...),
		}
	}
}

// recovering returns the layer that enables the password part with the
// forgotten-password recovery of the outbox whatever its wiring says, without
// registration.
func recovering(extra ...password.Options) layer {
	return func(box *outbox) iam.Options {
		base := password.Options{
			Reset: box.reset(),
		}

		return iam.Options{
			Password: iam.NewPassword(hasher(), append([]password.Options{base}, extra...)...),
		}
	}
}

// reset returns the password reset of the outbox: its signer, mailer and page,
// with the recording email function unless the wiring keeps the default
// wording.
func (box *outbox) reset() *iam.Reset {
	base := iam.ResetOptions{}
	if !box.wire.defaultEmail {
		base.Email = box.resetEmail
	}

	return iam.NewReset(box.signer, box.mailer, resetPage, base)
}

// verification returns the email verification of the outbox: its signer, mailer
// and page, with the recording email function unless the wiring keeps the
// default wording. extra literals are layered over it.
func (box *outbox) verification(extra ...iam.VerificationOptions) *iam.Verification {
	base := iam.VerificationOptions{}
	if !box.wire.defaultEmail {
		base.Email = box.verifyEmail
	}

	return iam.NewVerification(box.signer, box.mailer, verifyPage, append([]iam.VerificationOptions{base}, extra...)...)
}

// verifying returns the layer that gives the built-in directory the
// verification of the outbox, with extra literals layered over the
// verification.
func verifying(extra ...iam.VerificationOptions) layer {
	return func(box *outbox) iam.Options {
		return {
			Directory: iam.NewDirectory({
				Verification: box.verification(extra...),
			}),
		}
	}
}

// signUp lets a first provider login create a user, which is off by default.
var signUp = iam.ProviderOptions{
	SignUp: true,
}

// hasher returns a fast bcrypt hasher for tests.
func hasher() *hash.Hasher {
	return hash.New(bcrypthash.New({
		Cost: 4,
	}))
}

// cipher returns an AES encrypter over a fresh key.
func cipher(t *testing.T) *crypto.Encrypter {
	t.Helper()

	secret, err := key.GenerateShared()
	if err != nil {
		t.Fatalf("GenerateShared: %v", err)
	}
	ring, err := key.NewRing(secret)
	if err != nil {
		t.Fatalf("NewRing: %v", err)
	}
	driver, err := aescrypto.New(ring)
	if err != nil {
		t.Fatalf("aescrypto.New: %v", err)
	}
	encrypter, err := crypto.New(driver)
	if err != nil {
		t.Fatalf("crypto.New: %v", err)
	}

	return encrypter
}

// app is a composed facade behind a running server.
type app struct {
	identity *iam.IAM
	box      *outbox
	client   *apptest.Client
	router   *router.Router
}

// newApp composes a facade on db with reset and verification wired to an
// outbox, mounts it and serves it. Cookies are allowed over plain HTTP.
func newApp(t *testing.T, db *database.Database, instance string, configure ...layer) *app {
	t.Helper()

	return newAppWith(t, db, instance, both, configure...)
}

// newAppWith is [newApp] with the email features chosen.
func newAppWith(t *testing.T, db *database.Database, instance string, w wire, configure ...layer) *app {
	t.Helper()

	return newAppOn(t, db, instance, cache.New(memorycache.New()), w, configure...)
}

// newAppOn is [newAppWith] over the given cache, for tests that break part of
// it.
func newAppOn(t *testing.T, db *database.Database, instance string, store *cache.Cache, w wire, configure ...layer) *app {
	t.Helper()

	box := newBox(t, w)
	base := []layer{
		with({
			Instance: instance,
			Session: {
				AllowInsecure: true,
			},
		}),
	}
	if w.verify {
		base = append(base, verifying())
	}
	identity, err := construct(box, db, store, append(base, configure...)...)
	if err != nil {
		t.Fatalf("iam.New: %v", err)
	}
	migrateUp(t, db, identity.Migrations()...)
	if err := identity.Ping(testContext(t)); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	r := router.New()
	web := r.With(identity.Middleware())
	identity.Register(web)
	web.Get("/whoami", func(w http.ResponseWriter, r *http.Request) error {
		identity, ok := auth.FromContext(r.Context())
		if !ok {
			_, err := fmt.Fprint(w, "anonymous")

			return err
		}
		_, err := fmt.Fprintf(w, "%s|%d|%t", identity.Subject(), identity.Level(), identity.Session())

		return err
	})

	// /can/{name} and /is/{name} answer 204 when the request's identity passes
	// gate.HasPermission or gate.HasRole for name, and 403 otherwise.
	web.Get("/can/{name}", func(w http.ResponseWriter, r *http.Request) error {
		if err := gate.Authorize(r.Context(), gate.HasPermission(gate.NewPermission(r.PathValue("name")))); err != nil {
			return err
		}

		return response.Status(w, http.StatusNoContent)
	})
	web.Get("/is/{name}", func(w http.ResponseWriter, r *http.Request) error {
		if err := gate.Authorize(r.Context(), gate.HasRole(gate.NewRole(r.PathValue("name")))); err != nil {
			return err
		}

		return response.Status(w, http.StatusNoContent)
	})

	return &app{identity: identity, box: box, client: apptest.ServeRouter(t, r), router: r}
}

// code returns the TOTP code of a base32 secret at a step offset from now.
func code(t *testing.T, encoded string, offset time.Duration) string {
	t.Helper()

	secret, err := totp.DecodeSecret(encoded)
	if err != nil {
		t.Fatalf("DecodeSecret: %v", err)
	}
	value, err := totp.New("Example").Generate(secret, time.Now().Add(offset))
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	return value
}

// registerVerified signs email up on client and verifies it with the link the
// outbox received, as a user who clicked it would.
func registerVerified(t *testing.T, sys *app, client *apptest.Client, email string) {
	t.Helper()

	register(t, client, email)
	token := sys.box.lastVerify(t).Signed
	if reply := client.Post("/email/verify", `{"token":"`+token+`"}`); reply.Status != http.StatusNoContent {
		t.Fatalf("verify = %d %s", reply.Status, reply.Body)
	}
}

// register signs up email on client, which registration does not log in, then
// logs in, and fails unless both succeed.
func register(t *testing.T, client *apptest.Client, email string) apptest.Reply {
	t.Helper()

	reply := client.Post("/register", `{"email":"`+email+`","password":"correct horse"}`)
	if reply.Status != http.StatusAccepted {
		t.Fatalf("register = %d %s", reply.Status, reply.Body)
	}
	if login := client.Post("/login", `{"email":"`+email+`","password":"correct horse"}`); login.Status != http.StatusNoContent {
		t.Fatalf("login after registering = %d %s", login.Status, login.Body)
	}

	return reply
}

// testClientIP is the client address source of the tests: the X-Test-IP header
// when a test sets one to play several clients, else the host of r.RemoteAddr.
func testClientIP(r *http.Request) string {
	if ip := r.Header.Get("X-Test-IP"); ip != "" {
		return ip
	}

	return ratelimit.TrustedProxyKey()(r)
}

// newFacade composes a facade over an in-memory database without serving it.
func newFacade(t *testing.T, configure ...layer) (*iam.IAM, error) {
	t.Helper()

	return newFacadeWith(t, both, configure...)
}

// newFacadeWith is [newFacade] with the email features chosen.
func newFacadeWith(t *testing.T, w wire, configure ...layer) (*iam.IAM, error) {
	t.Helper()

	box := newBox(t, w)
	if w.verify {
		configure = append([]layer{verifying()}, configure...)
	}

	return construct(box, memoryDatabase(t), cache.New(memorycache.New()), configure...)
}
