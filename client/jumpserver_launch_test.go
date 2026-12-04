package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestJumpServerLaunchKeepsTicketInGoAndPinsNEC(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"id": "7acde774-c2ce-4478-a9bc-ddd953f01e51", "value": "one-time-secret", "host": "localhost", "port": 15900, "name": "Linux", "host_key": string(ssh.MarshalAuthorizedKey(key))}
	parse := func() (*jumpServerLaunch, error) {
		b, _ := json.Marshal(data)
		return readJumpServerLaunch(strings.NewReader(string(b)))
	}
	launch, err := parse()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(launch.server)
	if strings.Contains(string(b), "one-time-secret") || launch.profile.SSHPassword != "one-time-secret" || launch.profile.launchKey == nil {
		t.Fatal("invalid ticket handoff")
	}
	for field, value := range map[string]any{"id": "alice", "value": "", "host_key": "invalid", "port": 65536, "host": "-oProxyCommand"} {
		old := data[field]
		data[field] = value
		if _, err := parse(); err == nil {
			t.Errorf("accepted invalid %s", field)
		}
		data[field] = old
	}
}
