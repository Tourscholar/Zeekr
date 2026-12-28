package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestSessionFileKeepsPayloadLargerThanSecretsLimit(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	plain := bytes.Repeat([]byte("token"), 900) // 4500 bytes, above MaxSecretSize
	if len(plain) <= 2560 {
		t.Fatal("fixture is not larger than the Secrets limit")
	}
	path := filepath.Join(t.TempDir(), "session.box")
	if err := writeSession(path, key, plain); err != nil {
		t.Fatal(err)
	}
	got, err := readSession(path, key)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatal("restored session differs")
	}
	wrong := bytes.Repeat([]byte{8}, 32)
	if _, err := readSession(path, wrong); err == nil {
		t.Fatal("wrong key opened the session")
	}
}
