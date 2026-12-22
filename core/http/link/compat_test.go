package link_test

import (
	"testing"
	"time"

	"arkoren.dev/core/http/link"
	"arkoren.dev/foundation/key"
)

// fixtureRing returns a ring whose current key is current and whose previous
// keys are previous. Both are exactly 32 bytes.
func fixtureRing(t *testing.T, current string, previous ...string) key.Ring[key.Shared] {
	t.Helper()

	currentKey, err := key.NewShared([]byte(current))

	if err != nil {
		t.Fatal(err)
	}

	var previousKeys []key.Shared

	for _, value := range previous {
		previousKey, err := key.NewShared([]byte(value))

		if err != nil {
			t.Fatal(err)
		}

		previousKeys = append(previousKeys, previousKey)
	}

	ring, err := key.NewRing(currentKey, previousKeys...)

	if err != nil {
		t.Fatal(err)
	}

	return ring
}

const (
	compatCurrent  = "fixture-current-secret-012345678"
	compatPrevious = "fixture-previous-secret-01234567"
)

// TestSignedBytesMatchEarlierRelease signs permanent links with fixed keys and
// compares them byte for byte with links produced by the callback-based API that
// this API replaced. HMAC output is deterministic, so equal strings prove that
// the earlier code verifies what this code signs and the reverse.
func TestSignedBytesMatchEarlierRelease(t *testing.T) {
	t.Parallel()

	relative, err := link.New(fixtureRing(t, compatCurrent))

	if err != nil {
		t.Fatal(err)
	}

	absolute, err := link.New(fixtureRing(t, compatCurrent), {
		Origin: "https://app.example.com",
		IgnoreQuery: {
			"utm",
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	previous, err := link.New(fixtureRing(t, compatPrevious))

	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		signer *link.Signer
		path   string
		call   link.CallOptions
		want   string
	}{
		{
			"relative",
			relative,
			"/files?a=1&b=2",
			link.CallOptions{},
			"/files?a=1&b=2&signature=y-B6eBBG_H73n5CMfwyzgTntHFfWO_Mmz3fJz0zf3hM",
		},
		{
			"bound",
			relative,
			"/reset?user=42",
			link.CallOptions{
				Binding: link.NewBinding([]byte("hash-1")),
			},
			"/reset?signature=cs9cxTJ768O8yvFZej-hboNgectUdN3_lS09rBly94o&user=42",
		},
		{
			"bound empty",
			relative,
			"/reset",
			link.CallOptions{
				Binding: link.NewBinding(nil),
			},
			"/reset?signature=SUm8mjwzGTahD05kdC4ScQA9Fvt328O_udgSsAy8_yc",
		},
		{
			"absolute ignore",
			absolute,
			"/x?utm=1&id=9",
			link.CallOptions{},
			"https://app.example.com/x?id=9&signature=-RYS-kMADGJ5F0BpiLMPD1XntMsTmuh6eaZTZdSFEUc&utm=1",
		},
		{
			"previous key",
			previous,
			"/rotated",
			link.CallOptions{},
			"/rotated?signature=5rfMmmPLmiQ4X72qjzmaZ5yuqiVhEpYmJJ-m0v0hjCY",
		},
	}

	for _, tc := range cases {
		got, err := tc.signer.Sign(tc.path, tc.call)

		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}

		if got != tc.want {
			t.Errorf("%s: signed %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestEarlierReleaseTemporaryLinksVerify verifies temporary links produced by
// the earlier callback-based API (expiry far in the future), including one bound
// to a value, and a link signed by a previous key after rotation.
func TestEarlierReleaseTemporaryLinksVerify(t *testing.T) {
	t.Parallel()

	absolute, err := link.New(fixtureRing(t, compatCurrent), {
		Origin: "https://app.example.com",
		IgnoreQuery: {
			"utm",
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	rotated, err := link.New(fixtureRing(t, compatCurrent, compatPrevious))

	if err != nil {
		t.Fatal(err)
	}

	bound := "https://app.example.com/t?expires=4951509528&id=1&signature=Z8gcamejlAdQVYS1bxKLew5n2aKqNWCe0kLVe377Bxc"
	unbound := "https://app.example.com/t?expires=4951509528&id=2&signature=HO-MeaBb0lRdTxXUNyYtXiQ8IoW4FGyzXtJq0_i5pfI"

	if err := absolute.Verify(bound, {
		Binding: link.NewBinding([]byte("h")),
	}); err != nil {
		t.Fatalf("bound temporary link: %v", err)
	}

	if err := absolute.Verify(unbound); err != nil {
		t.Fatalf("temporary link: %v", err)
	}

	if err := absolute.Verify(bound); err == nil {
		t.Fatal("bound link verified without its binding")
	}

	if err := rotated.Verify("/rotated?signature=5rfMmmPLmiQ4X72qjzmaZ5yuqiVhEpYmJJ-m0v0hjCY"); err != nil {
		t.Fatalf("previous-key link: %v", err)
	}

	if time.Until(time.Unix(4951509528, 0)) <= 0 {
		t.Fatal("fixture expiry has passed; regenerate the fixtures")
	}
}
