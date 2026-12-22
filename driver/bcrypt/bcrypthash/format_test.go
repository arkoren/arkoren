package bcrypthash_test

import (
	"testing"

	"arkoren.dev/driver/bcrypt/bcrypthash"
)

// TestCheckAcceptsRecordsWrittenBeforeOptionLiterals verifies a record made by
// the earlier constructor verifies under the literal-based one. The
// stored format is the native bcrypt record, which both constructors write;
// a record made by this constructor was likewise accepted by the earlier
// release when the fixture was prepared.
func TestCheckAcceptsRecordsWrittenBeforeOptionLiterals(t *testing.T) {
	t.Parallel()

	stored := []byte("$2a$04$/7y1ePgl/t95yOhuwG6CLONN/7iM7MeAOFVRGqKh1WgQfAF1xwbHa")
	hasher := bcrypthash.New({
		Cost: 4,
	})

	matched, err := hasher.Check([]byte("correct horse"), stored)

	if err != nil || !matched || hasher.NeedsRehash(stored) {
		t.Fatalf("Check = %t, %v, rehash %t", matched, err, hasher.NeedsRehash(stored))
	}

	if !bcrypthash.New().NeedsRehash(stored) {
		t.Fatal("cost 4 record should need renewal under the default cost")
	}
}
