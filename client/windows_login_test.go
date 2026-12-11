package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

// Upgrading either end must leave connection authentication available.
func TestLegacyWindowsCredentialsAreIgnored(t *testing.T) {
	var p Profile
	if err := json.Unmarshal([]byte(`{"transport":"subsystem","host":"localhost","port":5922,"windowsAccount":"old-user","windowsPassword":"old-secret","storedWindowsPassword":true,"storedSSHPassword":true,"passwordRef":"old-ref"}`), &p); err != nil {
		t.Fatal(err)
	}
	if !p.StoredSSHPassword || p.PasswordRef != "old-ref" || p.validateTransport() != nil {
		t.Fatal("lost saved connection")
	}
	data, err := json.Marshal(p)
	if err != nil || bytes.Contains(bytes.ToLower(data), []byte("windows")) || bytes.Contains(data, []byte("old-secret")) {
		t.Fatal("retained legacy sign-in fields")
	}
	var passwords savedPasswords
	if err := json.Unmarshal([]byte(`{"ssh":"access","vnc":"desktop","windows":"old-secret"}`), &passwords); err != nil {
		t.Fatal(err)
	}
	if passwords != (savedPasswords{SSH: "access", VNC: "desktop"}) {
		t.Fatal("lost connection credentials")
	}
	data, err = json.Marshal(passwords)
	if err != nil || bytes.Contains(data, []byte("old-secret")) {
		t.Fatal("retained old Windows password")
	}
}
