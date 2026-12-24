package main

import (
	"crypto/rand"
	"errors"
	"os"
	"testing"
)

func isNotFound(err error) bool { return errors.Is(err, errPasswordNotFound) }

// Runs against the real Windows Credential Manager when SVNC_TEST_KEYCHAIN=1,
// mirroring TestUnlockSystemPasswordStore's gate.
func TestPasswordSystemStoreWindows(t *testing.T) {
	if os.Getenv("SVNC_TEST_KEYCHAIN") != "1" {
		t.Skip("requires a user session with an unlocked system password store")
	}
	store := newPasswordStore()
	if store == nil {
		t.Skip("system password store unavailable")
	}
	ref := "conn-fixture-" + rand.Text()
	t.Cleanup(func() {
		if err := store.Delete(ref); err != nil {
			t.Errorf("cleanup left a fixture credential: %v", err)
		}
	})
	if _, err := store.Get(ref); !isNotFound(err) {
		t.Fatalf("unexpected credential before write: %v", err)
	}
	secrets := savedPasswords{VNC: " vnc fixture\n中文 ' $! ", SSH: " ssh fixture "}
	if err := store.Set(ref, secrets); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(ref)
	if err != nil || got != secrets {
		t.Fatalf("connection credential did not round-trip: %+v (%v)", got, err)
	}
	if err := store.Set(ref, savedPasswords{SSH: " rotated"}); err != nil {
		t.Fatal(err)
	}
	got, err = store.Get(ref)
	if err != nil || got.SSH != " rotated" || got.VNC != "" || got.Unlock != "" {
		t.Fatalf("overwrite did not replace the whole record: %+v (%v)", got, err)
	}
	if err := store.Delete(ref); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ref); !isNotFound(err) {
		t.Fatalf("credential survived deletion: %v", err)
	}
	if err := store.Delete(ref); err != nil {
		t.Fatalf("deleting a missing credential must be idempotent: %v", err)
	}
}

// The connection store must not see or clobber unlock credentials, which share
// the process but use a different target namespace.
func TestPasswordStoreNamespaceIsolation(t *testing.T) {
	if os.Getenv("SVNC_TEST_KEYCHAIN") != "1" {
		t.Skip("requires a user session with an unlocked system password store")
	}
	connections, unlocks := newPasswordStore(), newUnlockPasswordStore()
	if connections == nil || unlocks == nil {
		t.Skip("system password store unavailable")
	}
	ref := "iso-fixture-" + rand.Text()
	t.Cleanup(func() {
		connections.Delete(ref)
		unlocks.Delete(ref)
	})
	if err := connections.Set(ref, savedPasswords{VNC: "conn-only"}); err != nil {
		t.Fatal(err)
	}
	if _, err := unlocks.Get(ref); !isNotFound(err) {
		t.Fatalf("unlock store leaked a connection credential: %v", err)
	}
	if err := unlocks.Set(ref, savedPasswords{Unlock: "unlock-only"}); err != nil {
		t.Fatal(err)
	}
	got, err := connections.Get(ref)
	if err != nil || got.VNC != "conn-only" || got.Unlock != "" {
		t.Fatalf("connection record was clobbered by the unlock store: %+v (%v)", got, err)
	}
}