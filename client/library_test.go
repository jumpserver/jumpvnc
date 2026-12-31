package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/egoist/mygo"
)

func testLibrary(t *testing.T) *libraryStore {
	t.Helper()
	return &libraryStore{filename: filepath.Join(t.TempDir(), "connections.json"),
		initial: Library{Version: 1, Folders: []Folder{}, Servers: []Server{}}, passwords: &memoryPasswordStore{values: map[string]savedPasswords{}}}
}

func testServer() Server {
	return Server{Name: "工作站 2", Profile: Profile{Host: "127.0.0.1", Port: 5922, User: "desktop",
		VNCPort: 5900, Identity: "~/.ssh/id_ed25519", KnownHosts: "~/.ssh/known_hosts", VNCPassword: "never-persist-this"}}
}

func TestProfileHostExcludesPort(t *testing.T) {
	p := Profile{Transport: "forward", Port: 22, VNCPort: 5900}
	for _, host := range []string{"desktop", "127.0.0.1", "::1", "[2001:db8::1]", "fe80::1%en0"} {
		p.Host, p.VNCHost = host, host
		if err := p.validateTransport(); err != nil {
			t.Fatalf("%s: %v", host, err)
		}
	}
	for _, host := range []string{"desktop:22", "127.0.0.1:59991", "[::1]:5900", "desktop:no-port"} {
		p.Host, p.VNCHost = host, "localhost"
		if p.validateTransport() == nil {
			t.Fatalf("accepted embedded SSH port in %s", host)
		}
		p.Host, p.VNCHost = "localhost", host
		if p.validateTransport() == nil {
			t.Fatalf("accepted embedded VNC port in %s", host)
		}
	}
}

func TestLibraryRoundTripAndFolderRemoval(t *testing.T) {
	s := testLibrary(t)
	lib, err := s.saveFolder(Folder{Name: " 工作 "})
	if err != nil {
		t.Fatal(err)
	}
	folder := lib.Folders[0]
	if folder.Name != "工作" {
		t.Fatal("name not trimmed")
	}
	server := testServer()
	server.FolderID = folder.ID
	lib, err = s.saveServer(server)
	if err != nil {
		t.Fatal(err)
	}
	server = lib.Servers[0]
	if server.ID == "" || server.CreatedAt == 0 || server.Profile.VNCPassword != "" {
		t.Fatalf("unexpected saved server: %+v", server)
	}
	data, err := os.ReadFile(s.filename)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("never-persist-this")) {
		t.Fatal("password persisted")
	}
	assertPrivateFile(t, s.filename)
	// Reload through a separate store, as after restarting the app.
	reopened := &libraryStore{filename: s.filename}
	lib, err = reopened.read()
	if err != nil || len(lib.Servers) != 1 || lib.Servers[0].ID != server.ID {
		t.Fatalf("reload failed: %v", err)
	}
	if _, err := reopened.favorite(server.ID, true); err != nil {
		t.Fatal(err)
	}
	server.Name = "重命名"
	server.Favorite = true
	server.CreatedAt = 1
	lib, err = reopened.saveServer(server)
	if err != nil {
		t.Fatal(err)
	}
	if lib.Servers[0].CreatedAt == 1 {
		t.Fatal("edit changed creation time")
	}
	lib, err = reopened.deleteFolder(folder.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Folders) != 0 || len(lib.Servers) != 1 || lib.Servers[0].FolderID != "" || !lib.Servers[0].Favorite {
		t.Fatal("folder deletion must preserve connections and favorites")
	}
	lib, err = reopened.deleteServers(server.ID)
	if err != nil || len(lib.Servers) != 0 {
		t.Fatalf("delete failed: %v", err)
	}
}

func TestRecentConnectionRequiresCurrentLocalDesktop(t *testing.T) {
	store := testLibrary(t)
	store.initial.Servers = []Server{{ID: "local", LastOpened: 123}, {ID: "other"}}
	saved, err := store.server("local")
	if err != nil {
		t.Fatal(err)
	}
	state := &viewerSession{store: store, server: saved, desktop: &Desktop{}}
	v := Viewer{sessions: map[*mygo.Page]*viewerSession{nil: state}}
	if err := v.DesktopConnected(t.Context(), "cancelled"); err == nil {
		t.Fatal("accepted a cancelled connection")
	}
	state.desktop.current = &session{id: "current", ctx: t.Context()}
	if err := v.DesktopConnected(t.Context(), "stale"); err == nil {
		t.Fatal("accepted a callback from a previous connection")
	}
	state.launch = &jumpServerLaunch{}
	if err := v.DesktopConnected(t.Context(), "current"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.filename); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("opening a tab, failed attempts or managed sessions wrote local history")
	}
	state.launch = nil
	if err := v.DesktopConnected(t.Context(), "current"); err != nil {
		t.Fatal(err)
	}
	reopened := &libraryStore{filename: store.filename}
	lib, err := reopened.read()
	if err != nil || len(lib.Servers) != 2 || lib.Servers[0].LastOpened <= 123 || lib.Servers[1].LastOpened != 0 {
		t.Fatalf("expected only the connected desktop to be updated: %+v, %v", lib.Servers, err)
	}
	if _, err := store.deleteServers("local"); err != nil {
		t.Fatal(err)
	}
	if err := v.DesktopConnected(t.Context(), "current"); err == nil {
		t.Fatal("accepted a deleted connection")
	}
}

func TestLibraryRejectsInvalidAndStaleEdits(t *testing.T) {
	s := testLibrary(t)
	lib, err := s.saveFolder(Folder{Name: "工作"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.saveFolder(Folder{Name: "工作"}); err == nil {
		t.Fatal("duplicate folder accepted")
	}
	server := testServer()
	server.FolderID = "deleted"
	if _, err := s.saveServer(server); err == nil {
		t.Fatal("missing folder accepted")
	}
	server.FolderID = lib.Folders[0].ID
	server.Profile.VNCPort = 70000
	if _, err := s.saveServer(server); err == nil {
		t.Fatal("invalid VNC port accepted")
	}
	server.Profile.VNCPort = 5900
	server.ID = "deleted"
	if _, err := s.saveServer(server); err == nil {
		t.Fatal("stale server edit recreated a connection")
	}
	if _, err := s.saveFolder(Folder{ID: "deleted", Name: "恢复"}); err == nil {
		t.Fatal("stale folder edit recreated a folder")
	}
}

func TestLibraryPreservesCorruptAndFutureFiles(t *testing.T) {
	for _, original := range []string{`{"version":`, `{"version":2}`, `{"version":1,"folders":[{"id":"same","name":"one"},{"id":"same","name":"two"}]}`} {
		t.Run(original, func(t *testing.T) {
			s := testLibrary(t)
			if err := os.WriteFile(s.filename, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := s.saveServer(testServer()); err == nil {
				t.Fatal("invalid library overwritten")
			}
			data, err := os.ReadFile(s.filename)
			if err != nil || string(data) != original {
				t.Fatal("original file changed")
			}
		})
	}
}

func TestLibraryConcurrentMutationsDoNotLoseConnections(t *testing.T) {
	s := testLibrary(t)
	var workers sync.WaitGroup
	for range 12 {
		workers.Go(func() {
			if _, err := s.saveServer(testServer()); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	lib, err := s.read()
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Servers) != 12 {
		t.Fatalf("lost updates: saved %d connections", len(lib.Servers))
	}
}

func TestSubsystemProfileAndLegacyLibrary(t *testing.T) {
	setTestHome(t, t.TempDir())
	profile := defaultProfile()
	if profile.Transport != "subsystem" || profile.Port != 5922 {
		t.Fatalf("unexpected default: %+v", profile)
	}
	s := testLibrary(t)
	server := testServer()
	server.Profile.Transport, server.Profile.VNCPort = "subsystem", 0
	lib, err := s.saveServer(server)
	if err != nil {
		t.Fatal(err)
	}
	if lib.Servers[0].Profile.Transport != "subsystem" {
		t.Fatal("subsystem setting not saved")
	}
	server.Profile.Transport = "unsupported"
	if _, err := s.saveServer(server); err == nil {
		t.Fatal("unknown transport accepted")
	}

	legacy := `{"version":1,"folders":[],"servers":[{"id":"legacy","name":"old Agent","profile":{"host":"127.0.0.1","port":2225,"vncPort":5905}}]}`
	if err := os.WriteFile(s.filename, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	lib, err = s.read()
	if err != nil {
		t.Fatal(err)
	}
	p := lib.Servers[0].Profile
	if p.Transport != "forward" || p.Port != 2225 || p.VNCPort != 5905 {
		t.Fatalf("changed legacy connection: %+v", p)
	}
	data, err := os.ReadFile(s.filename)
	if err != nil || string(data) != legacy {
		t.Fatal("reading library rewrote legacy file")
	}
}

func TestMinimalSVNCProfile(t *testing.T) {
	s := testLibrary(t)
	lib, err := s.saveServer(Server{Name: "desktop", Profile: Profile{Host: "desktop.example", TrustHostKey: "temporary-confirmation", TrustHost: "temporary-endpoint"}})
	if err != nil {
		t.Fatal(err)
	}
	p := lib.Servers[0].Profile
	if p.Port != 5922 || p.User != "" || p.Transport != "subsystem" || p.TrustHostKey != "" || p.TrustHost != "" {
		t.Fatalf("unexpected minimal profile defaults: %+v", p)
	}
	if p.Identity != "" || p.KnownHosts != "" {
		t.Fatal("minimal profile requires manual identity paths")
	}
	data, err := os.ReadFile(s.filename)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("temporary-confirmation")) || bytes.Contains(data, []byte("temporary-endpoint")) {
		t.Fatal("persisted a one-time host identity approval")
	}
}

func TestViewerProfileSavePreservesConnectionMetadata(t *testing.T) {
	s := testLibrary(t)
	server := testServer()
	server.Profile.User = ""
	server.Profile.StoredPassword = true
	lib, err := s.saveServer(server)
	if err != nil {
		t.Fatal(err)
	}
	server = lib.Servers[0]
	if _, err := s.favorite(server.ID, true); err != nil {
		t.Fatal(err)
	}
	server.Name = "renamed elsewhere"
	server.Favorite = true
	lib, err = s.saveServer(server)
	if err != nil {
		t.Fatal(err)
	}
	previous := lib.Servers[0]
	profile := previous.Profile
	profile.User = "entered-account"
	saved, err := s.saveConnectionProfile(previous.ID, profile)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Name != "renamed elsewhere" || !saved.Favorite || saved.FolderID != previous.FolderID || saved.CreatedAt != previous.CreatedAt || saved.LastOpened != previous.LastOpened {
		t.Fatal("viewer save overwrote manager metadata")
	}
	if !saved.Profile.StoredPassword || saved.Profile.PasswordRef != previous.Profile.PasswordRef {
		t.Fatal("saving a previously missing account discarded the saved password")
	}
	resolved, err := s.resolvePasswords(saved.ID, saved.Profile)
	if err != nil || resolved.VNCPassword != "never-persist-this" {
		t.Fatal("viewer credential save could not be reused")
	}
	profile.VNCPassword = "new-vnc-password"
	profile.StoredPassword = true
	saved, err = s.saveConnectionProfile(saved.ID, profile)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Profile.VNCPassword != "" {
		t.Fatal("viewer save returned a plaintext password")
	}
	resolved, err = s.resolvePasswords(saved.ID, saved.Profile)
	if err != nil || resolved.VNCPassword != "new-vnc-password" {
		t.Fatal("viewer save did not replace password")
	}
	if _, err := s.saveConnectionProfile("deleted", profile); err == nil {
		t.Fatal("viewer save recreated a deleted connection")
	}
	if _, err := s.saveConnectionProfile("", profile); err == nil {
		t.Fatal("viewer save created an unnamed connection")
	}
}

func TestRememberIdentityOnConnectionAndReload(t *testing.T) {
	s := testLibrary(t)
	server := testServer()
	server.Profile.Transport = "subsystem"
	server.Profile.Identity = ""
	server.Profile.StoredPassword = true
	lib, err := s.saveServer(server)
	if err != nil {
		t.Fatal(err)
	}
	saved := lib.Servers[0]
	target := saved.Profile
	target.Identity = "/demo/client_key"
	for _, change := range []func(*Profile){
		func(p *Profile) { p.PasswordRef = "older-revision" },
		func(p *Profile) { p.KnownHosts = "/another/trust-file" },
	} {
		other := target
		change(&other)
		if updated, err := s.rememberIdentity(saved.ID, other, ""); err != nil || updated != nil {
			t.Fatalf("unexpected result for a stale target: updated %v, error %v", updated != nil, err)
		}
	}
	updated, err := s.rememberIdentity(saved.ID, target, "")
	if err != nil || updated == nil || updated.StoredPassword || updated.PasswordRef != "" {
		t.Fatalf("key path change retained credentials or failed: %v", err)
	}
	if _, err := s.passwords.Get(saved.Profile.PasswordRef); !errors.Is(err, errPasswordNotFound) {
		t.Fatal("old credential bundle was not retired")
	}
	stale := target
	stale.Identity = "/demo/older-window"
	if updated, err := s.rememberIdentity(saved.ID, stale, ""); err != nil || updated != nil {
		t.Fatalf("stale window changed the identity: %v", err)
	}
	reopened := &libraryStore{filename: s.filename}
	lib, err = reopened.read()
	if err != nil || lib.Servers[0].Profile.Identity != target.Identity {
		t.Fatalf("private key path did not survive reload: %v", err)
	}
}

func TestMoveServersOnlyChangesSelectedFolders(t *testing.T) {
	s := testLibrary(t)
	s.initial.Folders = []Folder{{ID: "work", Name: "工作"}, {ID: "lab", Name: "测试"}}
	s.initial.Servers = []Server{
		{ID: "a", Name: "报表", FolderID: "work", Favorite: true, CreatedAt: 1, LastOpened: 2,
			Profile: Profile{Transport: "vnc", Host: "localhost", Port: 5901, PasswordRef: "saved", StoredPassword: true}},
		{ID: "b", Name: "报表", FolderID: "work", Profile: defaultProfile()},
		{ID: "c", Name: "桌面", Profile: defaultProfile()},
	}
	want := slices.Clone(s.initial.Servers)
	want[0].FolderID, want[2].FolderID = "lab", "lab"
	lib, err := s.moveServers([]string{"c", "a", "a"}, "lab")
	if err != nil || !slices.Equal(lib.Servers, want) {
		t.Fatalf("move changed unrelated data or order: %v", err)
	}
	if _, err := s.moveServers(nil, "lab"); err == nil {
		t.Fatal("accepted an empty selection")
	}
	if _, err := s.moveServers([]string{"a", "missing"}, "work"); err == nil {
		t.Fatal("accepted a missing connection")
	}
	if _, err := s.moveServers([]string{"b"}, "missing"); err == nil {
		t.Fatal("accepted a missing folder")
	}
	if lib, err := s.read(); err != nil || !slices.Equal(lib.Servers, want) {
		t.Fatalf("failed move changed the saved library: %v", err)
	}
	want[0].FolderID = ""
	if lib, err := s.moveServers([]string{"a"}, ""); err != nil || !slices.Equal(lib.Servers, want) {
		t.Fatalf("move to uncategorized failed: %v", err)
	}
}

func TestDeleteServersIsAtomicAndPreservesSharedCredentials(t *testing.T) {
	s := testLibrary(t)
	for _, ref := range []string{"shared", "unused"} {
		if err := s.passwords.Set(ref, savedPasswords{VNC: "test"}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.update(func(lib *Library) error {
		lib.Servers = []Server{
			{ID: "first", Profile: Profile{PasswordRef: "shared"}},
			{ID: "keep", Profile: Profile{PasswordRef: "shared"}},
			{ID: "last", Profile: Profile{PasswordRef: "unused"}},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.deleteServers("last", "missing"); err == nil {
		t.Fatal("stale selection accepted")
	}
	if lib, err := s.read(); err != nil || len(lib.Servers) != 3 {
		t.Fatalf("stale selection changed saved connections: %v", err)
	}
	if _, err := s.passwords.Get("unused"); err != nil {
		t.Fatal("stale selection removed a credential")
	}
	lib, err := s.deleteServers("last", "first", "first")
	if err != nil || len(lib.Servers) != 1 || lib.Servers[0].ID != "keep" {
		t.Fatalf("wrong surviving connections: %v", err)
	}
	if _, err := s.passwords.Get("shared"); err != nil {
		t.Fatal("survivor lost its credential")
	}
	if _, err := s.passwords.Get("unused"); !errors.Is(err, errPasswordNotFound) {
		t.Fatal("unused credential survived deletion")
	}
}
