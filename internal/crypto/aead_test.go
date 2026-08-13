package crypto

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestBoxRoundTripAndAuthentication(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	box, err := NewBox(key)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, nonce, err := box.Encrypt([]byte("private subscription"), []byte("cache:1"))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := box.Decrypt(ciphertext, nonce, []byte("cache:1"))
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != "private subscription" {
		t.Fatalf("unexpected plaintext %q", plain)
	}
	if _, err := box.Decrypt(ciphertext, nonce, []byte("cache:2")); err == nil {
		t.Fatal("expected additional data mismatch to fail")
	}
}

func TestDigestIsDeterministicAndDelimited(t *testing.T) {
	box, _ := NewBox(string(bytes.Repeat([]byte{'k'}, 32)))
	if !bytes.Equal(box.Digest([]byte("a"), []byte("bc")), box.Digest([]byte("a"), []byte("bc"))) {
		t.Fatal("digest is not deterministic")
	}
	if bytes.Equal(box.Digest([]byte("a"), []byte("bc")), box.Digest([]byte("ab"), []byte("c"))) {
		t.Fatal("digest parts are ambiguous")
	}
}
