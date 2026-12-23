package push_test

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"arkoren.dev/core/service/push"
	"arkoren.dev/core/service/push/pushtest"
)

func ExampleMessage() {
	fake := pushtest.New()
	sender := push.New(fake)
	data := map[string]string{"order": "42"}
	message := push.Message{
		To:    push.Token("native"),
		Title: "Ready",
		Body:  "Collect your order.",
		Data:  data,
	}

	if _, err := sender.Send(context.Background(), message); err != nil {
		fmt.Println("invalid message")

		return
	}

	data["order"] = "caller mutation"
	fmt.Println(fake.Sent()[0].Message.Title, fake.Sent()[0].Message.Data["order"])
	// Output: Ready 42
}

// browserSubscription derives a deterministic valid browser public key from a
// fixed scalar. This is fixture material, never production key generation.
func browserSubscription(t *testing.T) push.Subscription {
	t.Helper()

	scalar := make([]byte, 32)
	scalar[31] = 1

	key, err := ecdh.P256().NewPrivateKey(scalar)

	if err != nil {
		t.Fatal(err)
	}

	return push.Subscription{
		Endpoint: "https://push.example/send/secret-registration?credential=secret",
		Keys: push.SubscriptionKeys{
			P256DH: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
			Auth:   base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef")),
		},
	}
}

// expectPanic verifies callback misuse without recovering outside its call
// scope. A missing panic fails immediately after the supplied function returns.
func expectPanic(t *testing.T, call func()) {
	t.Helper()

	defer func() {
		if recover() == nil {
			t.Error("expected panic")
		}
	}()
	call()
}

func TestMessageAcceptsCanonicalSubscription(t *testing.T) {
	t.Parallel()

	message := push.Message{
		To:    browserSubscription(t),
		Title: "Ready 🌍",
		Body:  "Collect your order.",
		Data:  {"order": "42"},
	}

	if err := message.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestMessageAcceptsTokenAndOptionalEmptyContent(t *testing.T) {
	t.Parallel()

	message := push.Message{
		To:    push.Token("opaque-native-token"),
		Title: "Ready",
	}

	if err := message.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestMessageZeroInvalid(t *testing.T) {
	t.Parallel()

	if !errors.Is(push.Message{}.Validate(), push.ErrInvalidMessage) {
		t.Fatal("zero message validated")
	}
}

func TestMessageRejectsNoncanonicalRecipients(t *testing.T) {
	t.Parallel()

	registration := browserSubscription(t)
	token := push.Token("native")
	var missingSubscription *push.Subscription
	var missingToken *push.Token

	for _, recipient := range []push.Recipient{
		nil, missingSubscription, missingToken, &registration, &token, foreignRecipient{},
	} {
		message := push.Message{To: recipient, Title: "Ready"}

		if !errors.Is(message.Validate(), push.ErrInvalidMessage) {
			t.Fatalf("accepted noncanonical recipient %T", recipient)
		}
	}
}

// foreignRecipient embeds the sealed interface to model a foreign lookalike.
// Validation must reject it without invoking its nil embedded method.
type foreignRecipient struct {
	push.Recipient
}

func TestMessageRejectsInvalidNativeTokens(t *testing.T) {
	t.Parallel()

	for _, token := range []push.Token{"", "invalid-\xff"} {
		message := push.Message{To: token, Title: "Ready"}

		if !errors.Is(message.Validate(), push.ErrInvalidMessage) {
			t.Fatal("invalid token accepted")
		}
	}
}

func TestMessageRejectsInvalidTitles(t *testing.T) {
	t.Parallel()

	for _, title := range []string{"", "invalid-\xff"} {
		message := push.Message{To: push.Token("native"), Title: title}

		if !errors.Is(message.Validate(), push.ErrInvalidMessage) {
			t.Fatal("invalid title accepted")
		}
	}
}

func TestMessageRejectsUnsafeEndpointStructureWithoutLeakingIt(t *testing.T) {
	t.Parallel()

	for _, endpoint := range []string{
		"http://push.example/secret", "/secret", "https:///secret", "https://user:secret@push.example",
		"https://push.example/#secret", "https://push.example:secret", "https://push.example/%secret",
	} {
		registration := browserSubscription(t)
		registration.Endpoint = endpoint

		err := push.Message{To: registration, Title: "Ready"}.Validate()

		if !errors.Is(err, push.ErrInvalidMessage) {
			t.Fatal("invalid endpoint accepted")
		}

		if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "push.example") {
			t.Fatal("endpoint leaked through validation")
		}
	}
}

func TestMessageDoesNotApplyEndpointNetworkPolicy(t *testing.T) {
	t.Parallel()

	registration := browserSubscription(t)
	registration.Endpoint = "https://127.0.0.1/send"

	if err := (push.Message{To: registration, Title: "Ready"}).Validate(); err != nil {
		t.Fatalf("structural validation applied network policy: %v", err)
	}
}

// TestMessageRejectsEmptyEndpointFragment keeps an empty fragment delimiter
// subject to the same secret-safe rejection policy as nonempty fragments.
func TestMessageRejectsEmptyEndpointFragment(t *testing.T) {
	t.Parallel()

	registration := browserSubscription(t)
	registration.Endpoint += "#"
	err := push.Message{To: registration, Title: "Ready"}.Validate()

	if !errors.Is(err, push.ErrInvalidMessage) {
		t.Fatalf("empty fragment error = %v, want invalid message", err)
	}

	if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "push.example") {
		t.Fatal("fragment rejection disclosed the subscription endpoint")
	}
}

// TestMessagePreservesEncodedHashInEndpoint distinguishes encoded path/query
// data from a literal fragment delimiter without normalizing the subscription.
func TestMessagePreservesEncodedHashInEndpoint(t *testing.T) {
	t.Parallel()

	registration := browserSubscription(t)
	registration.Endpoint = "https://push.example/send/%23registration?key=%23secret"
	if err := (push.Message{To: registration, Title: "Ready"}).Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestMessageRejectsInvalidPublicKeysWithoutLeakingThem(t *testing.T) {
	t.Parallel()

	registration := browserSubscription(t)
	valid := registration.Keys.P256DH

	for _, key := range []string{
		"", "secret-invalid", valid + "=", valid + "\n",
		base64.RawURLEncoding.EncodeToString(make([]byte, 65)),
		base64.RawURLEncoding.EncodeToString(make([]byte, 33)),
	} {
		registration.Keys.P256DH = key

		err := push.Message{To: registration, Title: "Ready"}.Validate()

		if !errors.Is(err, push.ErrInvalidMessage) {
			t.Fatal("invalid public key accepted")
		}

		if strings.Contains(err.Error(), "secret-invalid") {
			t.Fatal("public key leaked")
		}
	}
}

func TestMessageRejectsInvalidAuthenticationSecrets(t *testing.T) {
	t.Parallel()

	registration := browserSubscription(t)
	valid := registration.Keys.Auth

	for _, secret := range []string{"", "secret-invalid", valid + "=", valid + "\n", "AA"} {
		registration.Keys.Auth = secret

		err := push.Message{To: registration, Title: "Ready"}.Validate()

		if !errors.Is(err, push.ErrInvalidMessage) {
			t.Fatal("invalid auth accepted")
		}

		if strings.Contains(err.Error(), "secret-invalid") {
			t.Fatal("auth secret leaked")
		}
	}
}

func TestMessageValidateOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		message push.Message
		want    string
	}{
		{
			name:    "recipient before title",
			message: {Body: "\xff"},
			want:    "recipient",
		},
		{
			name: "title before body and data",
			message: {
				To:   push.Token("native"),
				Body: "\xff",
				Data: {"key": "\xff"},
			},
			want: "title",
		},
		{
			name: "body before data",
			message: {
				To:    push.Token("native"),
				Title: "Ready",
				Body:  "\xff",
				Data:  {"\xff": "also invalid"},
			},
			want: "body",
		},
		{
			name: "metadata key",
			message: {
				To:    push.Token("native"),
				Title: "Ready",
				Data:  {"\xff": "valid"},
			},
			want: "metadata",
		},
		{
			name: "metadata value",
			message: {
				To:    push.Token("native"),
				Title: "Ready",
				Data:  {"key": "\xff"},
			},
			want: "metadata",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := test.message.Validate()

			if !errors.Is(err, push.ErrInvalidMessage) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate() = %v, want ErrInvalidMessage mentioning %q", err, test.want)
			}
		})
	}
}

func TestMessageCloneDetachesData(t *testing.T) {
	t.Parallel()

	message := push.Message{To: push.Token("native"), Title: "Ready", Data: {"order": "42"}}
	clone := message.Clone()
	message.Data["order"] = "source mutation"

	if !reflect.DeepEqual(clone.Data, map[string]string{"order": "42"}) {
		t.Fatal("clone shares the data map")
	}
}
