package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

const (
	sessionKeyName = "owner-key-v2"
	sessionFile    = "session.box"
)

var errNoSession = errors.New("no saved session")

func sessionPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, sessionFile), nil
}

func sessionSecret() ([]byte, error) {
	key, err := mygo.Secrets.Get(sessionKeyName)
	if err == nil && len(key) == 32 {
		return key, nil
	}
	if err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, err
	}
	key = make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := mygo.Secrets.Set(sessionKeyName, key); err != nil {
		return nil, err
	}
	return key, nil
}

func sealSession(key, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func openSession(key, blob []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(blob) < gcm.NonceSize() {
		return nil, errors.New("session blob too short")
	}
	nonce, data := blob[:gcm.NonceSize()], blob[gcm.NonceSize():]
	return gcm.Open(nil, nonce, data, nil)
}

func writeSession(path string, key, plain []byte) error {
	blob, err := sealSession(key, plain)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, blob, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readSession(path string, key []byte) ([]byte, error) {
	blob, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNoSession
	}
	if err != nil {
		return nil, err
	}
	return openSession(key, blob)
}

func storeSession(plain []byte) error {
	path, err := sessionPath()
	if err != nil {
		return err
	}
	key, err := sessionSecret()
	if err != nil {
		return err
	}
	if err := writeSession(path, key, plain); err != nil {
		return err
	}
	// The previous build tried to keep the whole session in Secrets and failed
	// once it passed 2560 bytes. Drop that leftover if it exists.
	_ = mygo.Secrets.Delete(sessionKey)
	return nil
}

func loadSession() ([]byte, error) {
	path, err := sessionPath()
	if err != nil {
		return nil, err
	}
	key, err := mygo.Secrets.Get(sessionKeyName)
	if err == nil && len(key) == 32 {
		plain, err := readSession(path, key)
		if err == nil {
			return plain, nil
		}
		if !errors.Is(err, errNoSession) {
			return nil, err
		}
	}
	if err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, err
	}
	old, err := mygo.Secrets.Get(sessionKey)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, errNoSession
	}
	return old, err
}

func dropSession() error {
	path, err := sessionPath()
	if err == nil {
		_ = os.Remove(path)
		_ = os.Remove(path + ".tmp")
	}
	if err := mygo.Secrets.Delete(sessionKeyName); err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
		return err
	}
	if err := mygo.Secrets.Delete(sessionKey); err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
		return err
	}
	return nil
}
