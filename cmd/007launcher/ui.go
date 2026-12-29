//go:build windows

package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFiles embed.FS

const releaseAPI = "https://api.github.com/repos/xXLinNix/Octopussy-v1.3.x/releases/latest"

// App is the launcher's state. dir is the install directory, shared with the
// server. op serialises server control and database replacement.
type App struct {
	dir string
	op  sync.Mutex

	mu          sync.Mutex // guards everything below
	settings    Settings
	settingsErr string
	slots       profileRegistry
	slotsErr    string
	starting    bool
	verified    string            // address and pids last confirmed to be Octopussy
	applied     map[string]string // environment the running server was started with
	exeKey      string            // cache key of exeState
	exeState    string
	profileKey  string // cache key of profileTop
	profileTop  *profile
	windows     int // open UI windows
	windowsAt   time.Time
	releaseURL  string
	tray        *tray

	token string
	host  string // host:port of the UI server
	quit  chan struct{}
	once  sync.Once
}

func newApp(dir string) *App {
	a := &App{dir: dir, quit: make(chan struct{}), windowsAt: time.Now()}
	s, err := loadSettings(dir)
	if err != nil {
		a.settingsErr = err.Error()
	}
	reg, rerr := loadProfileRegistry(dir, s.DBPath)
	if rerr != nil {
		a.slotsErr = rerr.Error()
	}
	if slot, ok := reg.activeSlot(); ok {
		s.DBPath = slot.File
	}
	a.settings, a.slots = s, reg
	return a
}

func (a *App) currentSettings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

// gamePath returns gamepath.txt, else the first detected install.
func (a *App) gamePath() string {
	if b, err := os.ReadFile(filepath.Join(a.dir, "gamepath.txt")); err == nil {
		if p := strings.TrimSpace(string(b)); p != "" {
			return p
		}
	}
	if found := detectGames(); len(found) > 0 {
		return found[0]
	}
	return ""
}

func (a *App) blobsDir() string {
	if d := a.currentSettings().BlobsDir; d != "" {
		return absPath(a.dir, d)
	}
	return filepath.Join(a.dir, "blobs")
}

// fileKey changes whenever the file at path does.
func fileKey(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s|%d|%d", path, fi.Size(), fi.ModTime().UnixNano())
}

type gameStatus struct {
	Running    bool   `json:"running"`
	Path       string `json:"path"`
	Exists     bool   `json:"exists"`
	PatchState string `json:"patchState"`
}

func (a *App) gameStatus() gameStatus {
	g := gameStatus{Path: a.gamePath(), Running: len(findProcesses(gameExe)) > 0}
	key := fileKey(g.Path)
	if g.Exists = key != ""; !g.Exists {
		return g
	}
	a.mu.Lock()
	cached, state := a.exeKey == key, a.exeState
	a.mu.Unlock()
	if !cached {
		img, err := os.ReadFile(g.Path)
		if err != nil {
			return g
		}
		state = patchState(img)
		a.mu.Lock()
		a.exeKey, a.exeState = key, state
		a.mu.Unlock()
	}
	g.PatchState = state
	return g
}

// lastProfile returns the most recently played profile, or nil.
func (a *App) lastProfile() *profile {
	path := a.dbPath()
	key := fileKey(path)
	a.mu.Lock()
	cached, top := a.profileKey == key, a.profileTop
	a.mu.Unlock()
	if cached {
		return top
	}
	list, err := listProfiles(path)
	if err != nil {
		return top // busy; try again on the next tick
	}
	top = nil
	if len(list) > 0 {
		top = &list[0]
	}
	a.mu.Lock()
	a.profileKey, a.profileTop = key, top
	a.mu.Unlock()
	return top
}

type status struct {
	Version     string       `json:"version"`
	Dir         string       `json:"dir"`
	Theme       string       `json:"theme"`
	Server      serverStatus `json:"server"`
	Game        gameStatus   `json:"game"`
	Profile     *profile     `json:"profile"`
	Slot        *profileSlot `json:"slot"`
	HasBlobs    bool         `json:"hasBlobs"`
	SettingsErr string       `json:"settingsError"`
	SlotsErr    string       `json:"slotsError,omitempty"`
}

func (a *App) status() status {
	_, err := os.Stat(filepath.Join(a.blobsDir(), "blobcache.json"))
	a.mu.Lock()
	settingsErr, slotsErr := a.settingsErr, a.slotsErr
	var slot *profileSlot
	if s, ok := a.slots.activeSlot(); ok {
		slot = &s
	}
	a.mu.Unlock()
	return status{
		Version:     version,
		Dir:         a.dir,
		Theme:       a.currentSettings().Theme,
		Server:      a.serverStatus(),
		Game:        a.gameStatus(),
		Profile:     a.lastProfile(),
		Slot:        slot,
		HasBlobs:    err == nil,
		SettingsErr: settingsErr,
		SlotsErr:    slotsErr,
	}
}

type settingsView struct {
	Settings
	Autostart bool `json:"autostart"`
}

func (a *App) saveSettings(v settingsView) error {
	a.mu.Lock()
	if slot, ok := a.slots.activeSlot(); ok {
		v.DBPath = slot.File
	}
	a.mu.Unlock()
	if err := v.Settings.validate(a.dir); err != nil {
		return err
	}
	running := len(a.ownServers()) > 0
	if err := saveSettings(a.dir, v.Settings); err != nil {
		return err
	}
	a.mu.Lock()
	if a.applied == nil && running {
		// Started before this window opened, with the settings saved then.
		a.applied = a.settings.serverEnv(a.dir)
	}
	a.settings, a.settingsErr = v.Settings, ""
	tray := a.tray
	a.mu.Unlock()
	if tray != nil {
		tray.setVisible(v.Tray)
	}
	if v.Autostart != autostartEnabled() {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		return setAutostart(v.Autostart, self)
	}
	return nil
}

func (a *App) setGamePath(p string) error {
	p = strings.Trim(strings.TrimSpace(p), `"`)
	if fi, err := os.Stat(p); err != nil || fi.IsDir() || !filepath.IsAbs(p) || !strings.EqualFold(filepath.Ext(p), ".exe") {
		return errors.New("Select the full path of 007FirstLight.exe.")
	}
	return writeFileAtomic(filepath.Join(a.dir, "gamepath.txt"), []byte(p))
}

// editExe runs a disk patch operation while the game is closed.
func (a *App) editExe(fn func(string) error) error {
	if len(findProcesses(gameExe)) > 0 {
		return errors.New("Close the game first.")
	}
	path := a.gamePath()
	if _, err := os.Stat(path); err != nil {
		return errors.New("007FirstLight.exe was not found. Set the game path first.")
	}
	err := fn(path)
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("Windows denied access to the game folder. Run the launcher as administrator to change the exe. (%w)", err)
	}
	return err
}

func (a *App) launchVanilla() error {
	g := a.gameStatus()
	switch {
	case !g.Exists:
		return errors.New("007FirstLight.exe was not found. Set the game path first.")
	case g.Running:
		return errors.New("007 First Light is already running.")
	case g.PatchState == statePatched:
		return errors.New("The exe is patched on disk. Restore it on the Game page to play without Octopussy.")
	case hostsPresent(hostsFile):
		return errors.New("The hosts entries still point the game at Octopussy. Remove them on the Game page first.")
	}
	return runDirect(g.Path)
}

type blobStatus struct {
	Dir       string `json:"dir"`
	Files     int    `json:"files"`
	Bytes     int64  `json:"bytes"`
	CacheJSON bool   `json:"cacheJson"`
	DiffJSON  bool   `json:"diffJson"`
}

func (a *App) blobStatus() blobStatus {
	b := blobStatus{Dir: a.blobsDir()}
	filepath.WalkDir(b.Dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				b.Files++
				b.Bytes += fi.Size()
			}
		}
		return nil
	})
	b.CacheJSON = fileKey(filepath.Join(b.Dir, "blobcache.json")) != ""
	b.DiffJSON = fileKey(filepath.Join(a.dir, "blobdiff.json")) != "" || fileKey(filepath.Join(b.Dir, "blobdiff.json")) != ""
	return b
}

func (a *App) openFolder(what string) error {
	dirs := map[string]string{
		"install": a.dir,
		"logs":    filepath.Join(a.dir, "logs"),
		"blobs":   a.blobsDir(),
		"data":    filepath.Dir(a.dbPath()),
		"game":    filepath.Dir(a.gamePath()),
	}
	if what == "release" {
		a.mu.Lock()
		u := a.releaseURL
		a.mu.Unlock()
		if !strings.HasPrefix(u, "https://github.com/") {
			return errors.New("No release page to open.")
		}
		return shellOpen("open", u, "")
	}
	dir := dirs[what]
	if fi, err := os.Stat(dir); dir == "" || dir == "." || err != nil || !fi.IsDir() {
		return errors.New("That folder does not exist yet.")
	}
	return shellOpen("explore", dir, "")
}

var releaseVersion = regexp.MustCompile(`\d+(\.\d+)+`)

type updateInfo struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Newer   bool   `json:"newer"`
}

// newerVersion compares dotted versions numerically.
func newerVersion(latest, current string) bool {
	l, c := strings.Split(latest, "."), strings.Split(current, ".")
	for i := range max(len(l), len(c)) {
		var x, y int
		if i < len(l) {
			x, _ = strconv.Atoi(l[i])
		}
		if i < len(c) {
			y, _ = strconv.Atoi(c[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func (a *App) checkUpdate(ctx context.Context) (updateInfo, error) {
	u := updateInfo{Current: version}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, releaseAPI, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return u, errors.New("Could not reach GitHub to check for updates.")
	}
	defer resp.Body.Close()
	var rel struct {
		Tag  string `json:"tag_name"`
		Name string `json:"name"`
		URL  string `json:"html_url"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&rel) != nil {
		return u, fmt.Errorf("GitHub did not return a release (HTTP %d).", resp.StatusCode)
	}
	a.mu.Lock()
	a.releaseURL = rel.URL
	a.mu.Unlock()
	// Release tags are not always versions; the title carries it then.
	if u.Latest = releaseVersion.FindString(rel.Tag + " " + rel.Name); u.Latest == "" {
		return u, errors.New("The latest GitHub release has no version number.")
	}
	u.Newer = newerVersion(u.Latest, version)
	return u, nil
}

func (a *App) diagnostics() string {
	st, s, b := a.status(), a.currentSettings(), a.blobStatus()
	var o strings.Builder
	fmt.Fprintf(&o, "Octopussy launcher %s\ninstall: %s\n", version, a.dir)
	fmt.Fprintf(&o, "server: %s on %s (pid %d, external %t)\n", st.Server.State, st.Server.Addr, st.Server.Pid, st.Server.External)
	fmt.Fprintf(&o, "game: %s (exists %t, running %t, exe %s)\n", st.Game.Path, st.Game.Exists, st.Game.Running, st.Game.PatchState)
	fmt.Fprintf(&o, "database: %s\nblobs: %s (%d files, %d MB, blobcache.json %t, blobdiff.json %t)\n", a.dbPath(), b.Dir, b.Files, b.Bytes>>20, b.CacheJSON, b.DiffJSON)
	if slot, ok := a.activeSlot(); ok {
		fmt.Fprintf(&o, "profile: %s (%s)\n", slot.Name, slot.File)
	}
	fmt.Fprintf(&o, "settings: seed=%t dev=%t stableKey=%t tray=%t autostart=%t hosts=%t\n", s.Seed, s.Dev, s.StableKey, s.Tray, autostartEnabled(), hostsPresent(hostsFile))
	if log := newestLog(filepath.Join(a.dir, "logs")); log != "" {
		t, _ := tailLog(log, map[string]bool{"WARN": true, "ERROR": true}, 20)
		fmt.Fprintf(&o, "\nlast warnings and errors in %s:\n", t.File)
		for _, e := range t.Entries {
			fmt.Fprintf(&o, "[%s] %s %s\n", e.Time, e.Level, e.Text)
		}
	}
	return o.String()
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		v = map[string]string{"error": err.Error()}
	} else if v == nil {
		v = struct{}{}
	}
	json.NewEncoder(w).Encode(v)
}

type request struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	What    string `json:"what"`
	Vanilla bool   `json:"vanilla"`
}

func (a *App) routes() http.Handler {
	api := http.NewServeMux()
	get := func(path string, fn func(*http.Request) (any, error)) {
		api.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			v, err := fn(r)
			reply(w, v, err)
		})
	}
	post := func(path string, fn func(*http.Request, request) (any, error)) {
		api.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			var req request
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
				reply(w, nil, errors.New("Invalid request."))
				return
			}
			v, err := fn(r, req)
			reply(w, v, err)
		})
	}
	do := func(fn func() error) func(*http.Request, request) (any, error) {
		return func(*http.Request, request) (any, error) { return nil, fn() }
	}

	get("/api/status", func(*http.Request) (any, error) { return a.status(), nil })
	api.HandleFunc("GET /api/events", a.handleEvents)
	post("/api/server/start", do(a.startServer))
	post("/api/server/stop", do(a.stopServer))
	post("/api/server/restart", do(a.restartServer))

	post("/api/game/launch", func(_ *http.Request, q request) (any, error) {
		if q.Vanilla {
			return nil, a.launchVanilla()
		}
		return nil, a.launchGame(a.gamePath(), false)
	})
	post("/api/game/stop", do(func() error {
		for _, p := range findProcesses(gameExe) {
			if err := killProcess(p.pid); err != nil {
				return err
			}
		}
		return nil
	}))
	post("/api/game/patch", do(func() error { return a.editExe(patchFile) }))
	post("/api/game/restore", do(func() error { return a.editExe(restoreFile) }))
	post("/api/game/path", func(_ *http.Request, q request) (any, error) { return nil, a.setGamePath(q.Path) })
	post("/api/game/browse", func(*http.Request, request) (any, error) {
		p, err := browseForExe(a.gamePath())
		if err == nil && p != "" {
			err = a.setGamePath(p)
		}
		return map[string]string{"path": p}, err
	})
	get("/api/game/detect", func(*http.Request) (any, error) { return detectGames(), nil })
	get("/api/hosts", func(*http.Request) (any, error) {
		return map[string]bool{"present": hostsPresent(hostsFile)}, nil
	})
	post("/api/hosts", func(_ *http.Request, q request) (any, error) {
		if q.What != "add" && q.What != "remove" {
			return nil, errors.New("Unknown hosts action.")
		}
		self, err := os.Executable()
		if err != nil {
			return nil, err
		}
		if err := shellOpen("runas", self, "-hosts "+q.What); err != nil {
			return nil, errors.New("Administrator approval was not given, so the hosts file is unchanged.")
		}
		// The elevated copy runs on its own; wait for its result.
		for range 50 {
			if hostsPresent(hostsFile) == (q.What == "add") {
				return nil, nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		return nil, errors.New("The hosts file did not change. Security software may be protecting it.")
	})

	get("/api/settings", func(*http.Request) (any, error) {
		return settingsView{a.currentSettings(), autostartEnabled()}, nil
	})
	api.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		v := settingsView{a.currentSettings(), autostartEnabled()}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&v); err != nil {
			reply(w, nil, errors.New("Invalid settings."))
			return
		}
		reply(w, nil, a.saveSettings(v))
	})

	get("/api/slots", func(*http.Request) (any, error) { return a.listProfileSlots(), nil })
	post("/api/slots/create", func(_ *http.Request, q request) (any, error) { return a.createProfileSlot(q.Name) })
	post("/api/slots/duplicate", func(_ *http.Request, q request) (any, error) { return a.duplicateProfileSlot(q.ID, q.Name) })
	post("/api/slots/rename", func(_ *http.Request, q request) (any, error) { return a.renameProfileSlot(q.ID, q.Name) })
	post("/api/slots/delete", func(_ *http.Request, q request) (any, error) { return a.deleteProfileSlot(q.ID) })
	post("/api/slots/switch", func(_ *http.Request, q request) (any, error) { return a.switchProfileSlot(q.ID) })
	get("/api/profiles", func(*http.Request) (any, error) { return listProfiles(a.dbPath()) })
	get("/api/profiles/{id}", func(r *http.Request) (any, error) { return getProfile(a.dbPath(), r.PathValue("id")) })
	post("/api/profiles/{id}/reset", func(r *http.Request, q request) (any, error) {
		var saved string
		err := a.withServerStopped(func() (err error) {
			saved, err = resetProfile(a.dbPath(), r.PathValue("id"), q.What)
			return err
		})
		return map[string]string{"backup": saved}, err
	})
	get("/api/backups", func(*http.Request) (any, error) { return listBackups(a.dbPath()) })
	post("/api/backups", func(*http.Request, request) (any, error) {
		name, err := backupDB(a.dbPath())
		return map[string]string{"backup": name}, err
	})
	post("/api/backups/restore", func(_ *http.Request, q request) (any, error) {
		var saved string
		err := a.withServerStopped(func() (err error) {
			saved, err = restoreDB(a.dbPath(), q.Name)
			return err
		})
		return map[string]string{"backup": saved}, err
	})

	get("/api/blobs", func(*http.Request) (any, error) { return a.blobStatus(), nil })
	get("/api/logs", func(r *http.Request) (any, error) {
		levels := map[string]bool{}
		for _, l := range strings.Split(r.URL.Query().Get("levels"), ",") {
			levels[l] = true
		}
		log := newestLog(filepath.Join(a.dir, "logs"))
		if log == "" {
			return logTail{Entries: []logLine{}}, nil
		}
		return tailLog(log, levels, 500)
	})
	get("/api/diagnostics", func(*http.Request) (any, error) {
		return map[string]string{"text": a.diagnostics()}, nil
	})
	get("/api/update", func(r *http.Request) (any, error) { return a.checkUpdate(r.Context()) })
	post("/api/open", func(_ *http.Request, q request) (any, error) { return nil, a.openFolder(q.What) })

	web, _ := fs.Sub(webFiles, "web")
	root := http.NewServeMux()
	root.Handle("/api/", api)
	root.Handle("/", http.FileServerFS(web))
	return a.guard(root)
}

const tokenCookie = "octopussy_launcher"

// guard keeps other local programs and web pages out: requests need the
// session token (handed over once in the URL, then kept in a cookie), the
// exact Host (DNS rebinding) and, if sent, our own Origin.
func (a *App) guard(next http.Handler) http.Handler {
	valid := func(t string) bool { return subtle.ConstantTimeCompare([]byte(t), []byte(a.token)) == 1 }
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); r.Host != a.host || o != "" && o != "http://"+a.host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/" && valid(r.URL.Query().Get("t")) {
			http.SetCookie(w, &http.Cookie{Name: tokenCookie, Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if c, err := r.Cookie(tokenCookie); err != nil || !valid(c.Value) {
			http.Error(w, "Open the launcher from its shortcut.", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// handleEvents streams the status. The open stream also tells the launcher
// that its window still exists.
func (a *App) handleEvents(w http.ResponseWriter, r *http.Request) {
	a.countWindow(1)
	defer a.countWindow(-1)
	w.Header().Set("Content-Type", "text/event-stream")
	rc := http.NewResponseController(w)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		b, _ := json.Marshal(a.status())
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil || rc.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-a.quit:
			return
		case <-tick.C:
		}
	}
}

func (a *App) countWindow(n int) {
	a.mu.Lock()
	a.windows += n
	a.windowsAt = time.Now()
	a.mu.Unlock()
}

func (a *App) shutdown() { a.once.Do(func() { close(a.quit) }) }

// openWindow shows url as an Edge app window, or in the default browser. Edge
// gets its own profile so the window is independent of the user's browser.
func (a *App) openWindow(url string) error {
	if edge := edgePath(); edge != "" {
		err := exec.Command(edge, "--app="+url, "--window-size=1120,780",
			"--user-data-dir="+filepath.Join(a.dir, "ui-profile"),
			"--no-first-run", "--no-default-browser-check", "--disable-background-mode", "--disable-sync").Start()
		if err == nil {
			return nil
		}
	}
	return shellOpen("open", url, "")
}

// runningUI returns the URL of a launcher that is already open, if any.
func (a *App) runningUI() string {
	b, err := os.ReadFile(filepath.Join(a.dir, "launcher-ui.url"))
	if err != nil {
		return ""
	}
	url := strings.TrimSpace(string(b))
	c := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Get(url)
	if err != nil {
		return ""
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		return ""
	}
	return url
}

func (a *App) runUI() error {
	if url := a.runningUI(); url != "" {
		return a.openWindow(url)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	buf := make([]byte, 16)
	rand.Read(buf)
	a.token, a.host = hex.EncodeToString(buf), ln.Addr().String()
	url := "http://" + a.host + "/?t=" + a.token
	urlFile := filepath.Join(a.dir, "launcher-ui.url")
	if err := os.WriteFile(urlFile, []byte(url), 0o600); err != nil {
		return err
	}
	defer os.Remove(urlFile)

	srv := &http.Server{Handler: a.routes(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	defer srv.Close()

	go a.runTray(url)
	defer func() {
		a.mu.Lock()
		t := a.tray
		a.mu.Unlock()
		if t != nil {
			t.setVisible(false)
		}
	}()

	if err := a.openWindow(url); err != nil {
		return fmt.Errorf("could not open the launcher window: %w", err)
	}
	go a.watchWindows()
	<-a.quit
	return nil
}

// watchWindows ends the launcher once its window is closed, unless it is meant
// to stay in the tray. The server keeps running either way.
func (a *App) watchWindows() {
	seen := false
	for range time.Tick(time.Second) {
		a.mu.Lock()
		open, idle, stay := a.windows, time.Since(a.windowsAt), a.settings.Tray && a.tray != nil
		a.mu.Unlock()
		seen = seen || open > 0
		grace := time.Minute // the first start of Edge can be slow
		if seen {
			grace = 5 * time.Second // reloads reconnect at once
		}
		if open == 0 && !stay && idle > grace {
			a.shutdown()
			return
		}
	}
}

func (a *App) runTray(url string) {
	runtime.LockOSThread()
	icon, err := webFiles.ReadFile("web/icon.png")
	if err != nil {
		return
	}
	run := func(fn func() error) func() {
		return func() {
			if err := fn(); err != nil {
				messageBox("Octopussy Launcher", err.Error())
			}
		}
	}
	open := run(func() error { return a.openWindow(url) })
	menu := func() []trayItem {
		server := trayItem{"Start server", run(a.startServer)}
		if len(a.ownServers()) > 0 {
			server = trayItem{"Stop server", run(a.stopServer)}
		}
		return []trayItem{
			{"Open launcher", open},
			{"Play 007 First Light", run(func() error { return a.launchGame(a.gamePath(), false) })},
			server,
			{},
			{"Quit launcher", a.shutdown},
		}
	}
	newTray(icon, open, menu, func(t *tray) {
		a.mu.Lock()
		a.tray = t
		on := a.settings.Tray
		a.mu.Unlock()
		t.setVisible(on)
	})
}
