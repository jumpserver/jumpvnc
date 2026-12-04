package main

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/crypto/ssh"
)

// JumpServer Desktop passes a short-lived grant over stdin. Only the public
// server description crosses the Viewer page bridge.
type jumpServerLaunch struct {
	server  Server
	profile Profile
}

var launchID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func readJumpServerLaunch(r io.Reader) (*jumpServerLaunch, error) {
	var data struct {
		ID, Value, Host, Name string
		Port                  int
		HostKey               string `json:"host_key"`
	}
	raw, err := io.ReadAll(io.LimitReader(r, 16385))
	if err != nil || len(raw) > 16384 || json.Unmarshal(raw, &data) != nil ||
		!launchID.MatchString(data.ID) || data.Value == "" || len(data.Value) > 1024 ||
		!validHost(data.Host) || data.Port < 1 || data.Port > 65535 ||
		data.Name == "" || strings.IndexFunc(data.Name, unicode.IsControl) >= 0 {
		return nil, errors.New("无效的 JumpServer 连接票据")
	}
	key, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(data.HostKey))
	if err != nil || len(rest) != 0 || len(options) != 0 {
		return nil, errors.New("无效的 NEC 主机公钥")
	}
	p := Profile{Transport: "subsystem", Host: data.Host, Port: data.Port, User: "JMS-" + data.ID}
	launch := &jumpServerLaunch{server: Server{ID: data.ID, Name: data.Name, Profile: p, FromJumpServer: true}, profile: p}
	launch.profile.SSHPassword = data.Value
	launch.profile.launchKey = key
	return launch, nil
}
