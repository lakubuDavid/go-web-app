package auth

import (
	"errors"
	"strings"
	"testing"
)

func testHasher() *Hasher {
	return NewHasher(Argon2Config{Memory: 8 * 1024, Time: 1, Threads: 1, KeyLen: 32}, 12, 128)
}

func TestHasherRoundTrip(t *testing.T) {
	h := testHasher()
	const password = "correct horse battery staple"

	encoded, err := h.Hash(password)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=8192,t=1,p=1$") {
		t.Fatalf("unexpected hash format: %s", encoded)
	}

	ok, err := h.Verify(encoded, password)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("correct password rejected")
	}

	ok, err = h.Verify(encoded, "wrong password entirely")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("wrong password accepted")
	}
}

func TestHasherSaltsEachHash(t *testing.T) {
	h := testHasher()
	a, err := h.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.Hash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("two hashes of the same password are identical")
	}
}

func TestHasherValidateLength(t *testing.T) {
	h := testHasher()

	if err := h.Validate(strings.Repeat("a", 11)); !errors.Is(err, ErrPasswordTooShort) {
		t.Errorf("11 bytes: got %v, want ErrPasswordTooShort", err)
	}
	if err := h.Validate(strings.Repeat("a", 12)); err != nil {
		t.Errorf("12 bytes: got %v, want nil", err)
	}
	if err := h.Validate(strings.Repeat("a", 129)); !errors.Is(err, ErrPasswordTooLong) {
		t.Errorf("129 bytes: got %v, want ErrPasswordTooLong", err)
	}
}

func TestHasherRejectsMalformedHash(t *testing.T) {
	h := testHasher()
	for _, bad := range []string{"", "plain", "$argon2id$v=19$m=1,t=1,p=1$onlyfour", "$bcrypt$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA"} {
		if _, err := h.Verify(bad, "correct horse battery staple"); err == nil {
			t.Errorf("Verify(%q) should fail", bad)
		}
	}
}
