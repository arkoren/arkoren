package argon2hash_test

import (
	"testing"

	"arkoren.dev/driver/argon2/argon2hash"
)

// TestCheckAcceptsRecordsWrittenBeforeOptionLiterals verifies records produced
// by the earlier constructor, with the default policy and with a cheap
// one, still verify and need no renewal under the equivalent literal. The same
// bytes were also verified in the other direction: a record made by this
// constructor was accepted by the earlier release.
func TestCheckAcceptsRecordsWrittenBeforeOptionLiterals(t *testing.T) {
	t.Parallel()

	cheap := []byte("$argon2id$v=19$m=8,t=1,p=1$rxOcmebwZDcCtauoLvz7ig$tRYFVhiLCnhwJjqOSizEb2oHGS/ENx4tsWSXdMXxgBk")
	standard := []byte("$argon2id$v=19$m=65536,t=3,p=4$kE6/xI6tvxktYqU7TMDmJA$+7Ij09SFHbDgdkSAozFb3E1gr0MQJaoiHFbBQzcPYSY")
	cheapDriver := argon2hash.New({
		TimeCost:    1,
		MemoryCost:  8,
		Parallelism: 1,
	})

	matched, err := cheapDriver.Check([]byte("correct horse"), cheap)

	if err != nil || !matched || cheapDriver.NeedsRehash(cheap) {
		t.Fatalf("Check(cheap) = %t, %v, rehash %t", matched, err, cheapDriver.NeedsRehash(cheap))
	}

	matched, err = argon2hash.New().Check([]byte("correct horse"), standard)

	if err != nil || !matched || argon2hash.New().NeedsRehash(standard) {
		t.Fatalf("Check(standard) = %t, %v", matched, err)
	}
}
