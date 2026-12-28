//go:build windows

package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/thepeacockproject/Octopussy/internal/persistence"
)

func fakeExe(build string) []byte {
	return []byte("MZ" + build + "\x00https://{0}\x00\x00\x00\x00\x00mid\x00kconf.ioi-cloud.com\x00end")
}

func mustWrite(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPatchAndRestoreRoundTrip(t *testing.T) {
	orig := fakeExe("v2")
	exe := mustWrite(t, filepath.Join(t.TempDir(), "game.exe"), orig)
	if err := patchFile(exe); err != nil {
		t.Fatal(err)
	}
	if got := patchState(mustRead(t, exe)); got != statePatched {
		t.Errorf("state after patch = %s", got)
	}
	if !bytes.Equal(mustRead(t, exe+".bak"), orig) {
		t.Error("backup is not the original exe")
	}
	if err := restoreFile(exe); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, exe), orig) {
		t.Error("restore did not bring back the original bytes")
	}
}

func TestStaleBackupNeverReplacesNewerBuild(t *testing.T) {
	exe := mustWrite(t, filepath.Join(t.TempDir(), "game.exe"), fakeExe("v2"))
	mustWrite(t, exe+".bak", fakeExe("v1"))
	if err := patchFile(exe); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, exe+".bak"), fakeExe("v2")) {
		t.Error("backup was not refreshed for the new build")
	}
	if old, _ := filepath.Glob(exe + ".bak-*"); len(old) != 1 || !bytes.Equal(mustRead(t, old[0]), fakeExe("v1")) {
		t.Errorf("old backup not kept: %v", old)
	}
	mustWrite(t, exe+".bak", fakeExe("v1"))
	if err := restoreFile(exe); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, exe), fakeExe("v2")) {
		t.Error("restore downgraded the exe")
	}
}

func TestPatchRejectsUnknownBuild(t *testing.T) {
	exe := mustWrite(t, filepath.Join(t.TempDir(), "game.exe"), []byte("MZ nothing here"))
	if patchFile(exe) == nil || restoreFile(exe) == nil {
		t.Error("unknown build accepted")
	}
	if patchState(mustRead(t, exe)) != stateUnknown {
		t.Error("state should be unknown")
	}
}

func TestDefaultSettingsFollowInstaller(t *testing.T) {
	for name, tc := range map[string]struct {
		env  map[string]string
		seed bool
		addr string
	}{
		"no installer":  {nil, true, defaultAddr},
		"seed unticked": {map[string]string{"OCTOPUSSY_ADDR": "127.0.0.1:80"}, false, defaultAddr},
		"seed ticked":   {map[string]string{"OCTOPUSSY_ADDR": "127.0.0.1:81", "OCTOPUSSY_SEED_FINISHED_CAMPAIGN": "1"}, true, "127.0.0.1:81"},
		"seed off":      {map[string]string{"OCTOPUSSY_SEED_FINISHED_CAMPAIGN": "0"}, false, defaultAddr},
	} {
		if s := defaultSettings(func(k string) string { return tc.env[k] }); s.Seed != tc.seed || s.Addr != tc.addr {
			t.Errorf("%s: got seed=%t addr=%s", name, s.Seed, s.Addr)
		}
	}
}

func TestSettingsValidateAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	good := Settings{Addr: "127.0.0.1:80", DBPath: "octopussy.db", Theme: "dark", StableKey: true}
	if err := good.validate(dir); err != nil {
		t.Fatal(err)
	}
	if err := saveSettings(dir, good); err != nil {
		t.Fatal(err)
	}
	if got, err := loadSettings(dir); err != nil || got != good {
		t.Errorf("loaded %+v, %v", got, err)
	}
	for _, change := range []func(*Settings){
		func(s *Settings) { s.Addr = "80" },
		func(s *Settings) { s.Addr = "127.0.0.1:0" },
		func(s *Settings) { s.Addr = "example.com:80" },
		func(s *Settings) { s.DBPath = `missing\x.db` },
		func(s *Settings) { s.DBPath = dir },
		func(s *Settings) { s.BlobsDir = "missing" },
		func(s *Settings) { s.Theme = "blue" },
	} {
		s := good
		change(&s)
		if s.validate(dir) == nil {
			t.Errorf("accepted %+v", s)
		}
	}
}

func TestServerEnvOverridesInherited(t *testing.T) {
	s := Settings{Addr: "127.0.0.1:80", DBPath: "a.db"}
	env := strings.Join(mergeEnv([]string{"PATH=x", "octopussy_addr=old", "OCTOPUSSY_BLOBS_DIR=old"}, s.serverEnv(`C:\o`)), "\n")
	for _, want := range []string{"PATH=x", "OCTOPUSSY_ADDR=127.0.0.1:80", `OCTOPUSSY_DB=C:\o\a.db`, "OCTOPUSSY_DEV=false"} {
		if !strings.Contains(env, want) {
			t.Errorf("missing %s in\n%s", want, env)
		}
	}
	if strings.Contains(env, "old") {
		t.Errorf("inherited value kept:\n%s", env)
	}
}

func TestDetectSteamAndEpicLayouts(t *testing.T) {
	root := t.TempDir()
	lib := filepath.Join(root, "Lib")
	exe := mustWrite(t, filepath.Join(lib, steamGameRel), nil)
	esc := func(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }
	mustWrite(t, filepath.Join(root, `steamapps\libraryfolders.vdf`), []byte(`"libraryfolders" { "0" { "path"  "`+esc(lib)+`" } }`))
	if got := steamLibraries(root); len(got) != 1 || got[0] != lib {
		t.Fatalf("libraries = %v", got)
	}
	mustWrite(t, filepath.Join(root, "a.item"), []byte(`{"DisplayName":"007 First Light","InstallLocation":"`+esc(root)+`"}`))
	mustWrite(t, filepath.Join(root, "b.item"), []byte(`{"DisplayName":"Other","InstallLocation":"C:\\x"}`))
	if got := epicInstalls(root); len(got) != 1 || got[0] != root {
		t.Errorf("epic = %v", got)
	}
	if got := existingExes([]string{exe, strings.ToUpper(exe), filepath.Join(root, "none.exe")}); len(got) != 1 {
		t.Errorf("existing = %v", got)
	}
}

func TestHostsBlock(t *testing.T) {
	const before = "127.0.0.1 localhost\r\n# mine"
	path := mustWrite(t, filepath.Join(t.TempDir(), "hosts"), []byte(before))
	for range 2 { // adding twice keeps one block
		if err := editHosts(path, "add"); err != nil {
			t.Fatal(err)
		}
	}
	if got := string(mustRead(t, path)); strings.Count(got, hostsBegin) != 1 || !strings.Contains(got, "127.0.0.1 knt.online\r\n") {
		t.Errorf("after add:\n%s", got)
	}
	if err := editHosts(path, "remove"); err != nil {
		t.Fatal(err)
	}
	if got := string(mustRead(t, path)); got != before+"\r\n" {
		t.Errorf("after remove: %q", got)
	}
	mustWrite(t, path, []byte(hostsBegin+"\r\n1.1.1.1 keep\r\n"))
	if editHosts(path, "remove") == nil {
		t.Error("removed a block without an end marker")
	}
}

func TestParseLog(t *testing.T) {
	in := "tail of a cut line\n" +
		"\x1b[90m[10:00:00.123]\x1b[0m [\x1b[34mINFO\x1b[0m] hello \x1b[36mstatus\x1b[0m=200\n" +
		"\x1b[90m[10:00:01.000]\x1b[0m [\x1b[36mDEBUG\x1b[0m] dump\r\nbody\r\n" +
		"2026/12/28 10:00:02 ERROR server exited error=\"bind\"\n"
	got := parseLog([]byte(in), map[string]bool{"INFO": true, "ERROR": true}, 10)
	if len(got) != 2 || got[0] != (logLine{"10:00:00", "INFO", "hello status=200"}) || got[1].Level != "ERROR" {
		t.Errorf("entries = %+v", got)
	}
	if got = parseLog([]byte(in), map[string]bool{"DEBUG": true}, 10); len(got) != 1 || got[0].Text != "dump\nbody" {
		t.Errorf("debug = %+v", got)
	}
}

func TestNewerVersion(t *testing.T) {
	for _, tc := range []struct {
		latest, current string
		want            bool
	}{{"1.4.1", "1.4.0", true}, {"1.10.0", "1.9.9", true}, {"1.4.0", "1.4.0", false}, {"1.4", "1.4.0", false}, {"1.3.9", "1.4.0", false}} {
		if newerVersion(tc.latest, tc.current) != tc.want {
			t.Errorf("newerVersion(%s, %s) != %t", tc.latest, tc.current, tc.want)
		}
	}
}

// seedDB creates a database with the real schema. The folder name has
// characters that need escaping in a SQLite URI.
func seedDB(t *testing.T, users ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "a b#100%")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "octopussy.db")
	mustWrite(t, path, nil)
	ctx := context.Background()
	// The server's plain DSN cannot express this path, so migrate a sibling.
	plain := filepath.Join(t.TempDir(), "plain.db")
	st, err := persistence.Open(persistence.Config{DSN: plain, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		if err := st.EnsureUser(ctx, u, "Bond-"+u, "steam", u); err != nil {
			t.Fatal(err)
		}
		row, err := st.EnsureMissionProgression(ctx, u, "m1")
		if err != nil {
			t.Fatal(err)
		}
		row.Completed = true
		if err := st.UpdateMissionProgression(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(plain, path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProfilesResetAndRestore(t *testing.T) {
	path := seedDB(t, "u1", "u2")
	list, err := listProfiles(path)
	if err != nil || len(list) != 2 || list[0].Missions != 1 || !strings.HasPrefix(list[0].Gamertag, "Bond-") {
		t.Fatalf("profiles = %+v, %v", list, err)
	}

	saved, err := resetProfile(path, "u1", "missions")
	if err != nil {
		t.Fatal(err)
	}
	if d, err := getProfile(path, "u1"); err != nil || len(d.MissionRows) != 0 {
		t.Errorf("u1 after reset = %+v, %v", d, err)
	}
	if d, err := getProfile(path, "u2"); err != nil || len(d.MissionRows) != 1 {
		t.Errorf("u2 was touched: %+v, %v", d, err)
	}
	if _, err := resetProfile(path, "u2", "all"); err != nil {
		t.Fatal(err)
	}
	if _, err := getProfile(path, "u2"); err == nil {
		t.Error("u2 still exists")
	}

	if _, err := restoreDB(path, saved); err != nil {
		t.Fatal(err)
	}
	if list, err := listProfiles(path); err != nil || len(list) != 2 || list[0].Missions != 1 {
		t.Errorf("after restore = %+v, %v", list, err)
	}
	if _, err := restoreDB(path, `..\other.db`); err == nil {
		t.Error("restored a file that is not a listed backup")
	}
	mustWrite(t, path+".bak-broken", []byte("not a database"))
	if _, err := restoreDB(path, "octopussy.db.bak-broken"); err == nil {
		t.Error("restored a broken backup")
	}
}

func testApp(t *testing.T) (*App, *httptest.Server) {
	t.Helper()
	a := newApp(t.TempDir())
	a.settings = Settings{Addr: freeAddr(t), DBPath: "octopussy.db", Theme: "system"}
	a.token = "secret"
	srv := httptest.NewServer(a.routes())
	t.Cleanup(srv.Close)
	a.host = strings.TrimPrefix(srv.URL, "http://")
	return a, srv
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func call(t *testing.T, method, url, body string, edit func(*http.Request)) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: tokenCookie, Value: "secret"})
	if edit != nil {
		edit(req)
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestGuard(t *testing.T) {
	_, srv := testApp(t)
	for name, tc := range map[string]struct {
		path string
		edit func(*http.Request)
		want int
	}{
		"cookie":       {"/api/settings", nil, 200},
		"no cookie":    {"/api/settings", func(r *http.Request) { r.Header.Del("Cookie") }, 403},
		"other origin": {"/api/settings", func(r *http.Request) { r.Header.Set("Origin", "http://evil.test") }, 403},
		"other host":   {"/api/settings", func(r *http.Request) { r.Host = "evil.test" }, 403},
		"token url":    {"/?t=secret", func(r *http.Request) { r.Header.Del("Cookie") }, 303},
		"wrong token":  {"/?t=nope", func(r *http.Request) { r.Header.Del("Cookie") }, 403},
		"page":         {"/", nil, 200},
	} {
		if got, _ := call(t, "GET", srv.URL+tc.path, "", tc.edit); got != tc.want {
			t.Errorf("%s: status %d, want %d", name, got, tc.want)
		}
	}
}

func TestDatabaseChangesNeedStoppedServer(t *testing.T) {
	a, srv := testApp(t)
	if err := copyFile(seedDB(t, "u1"), a.dbPath()); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", a.settings.Addr)
	if err != nil {
		t.Fatal(err)
	}
	fake := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"Versions":[{"Name":"pc-prod"}]}`)
	})}
	go fake.Serve(ln)
	if got := a.serverStatus(); got.State != "running" || !got.External {
		t.Errorf("status with foreign server = %+v", got)
	}
	reset := srv.URL + "/api/profiles/u1/reset"
	if code, body := call(t, "POST", reset, `{"what":"all"}`, nil); code != 400 || !strings.Contains(body, "Stop the server") {
		t.Errorf("reset while running: %d %s", code, body)
	}
	fake.Close()
	if got := a.serverStatus().State; got != "stopped" {
		t.Errorf("state after close = %s", got)
	}
	if code, body := call(t, "POST", reset, `{"what":"all"}`, nil); code != 200 {
		t.Errorf("reset while stopped: %d %s", code, body)
	}
}

func TestPortUsedByAnotherProgram(t *testing.T) {
	a, _ := testApp(t)
	ln, err := net.Listen("tcp", a.settings.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go http.Serve(ln, http.NotFoundHandler())
	if got := a.serverStatus().State; got != "blocked" {
		t.Errorf("state = %s, want blocked", got)
	}
	if err := a.startServer(); err == nil || !strings.Contains(err.Error(), "Another program") {
		t.Errorf("start = %v", err)
	}
}
