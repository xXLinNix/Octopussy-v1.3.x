//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	serverExe = "Octopussy.exe"
	gameExe   = "007FirstLight.exe"
)

type process struct {
	pid     uint32
	path    string
	started time.Time
}

// findProcesses lists running processes with the given image name.
func findProcesses(name string) []process {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var out []process
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), name) {
			continue
		}
		p := process{pid: e.ProcessID}
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, p.pid); err == nil {
			buf := make([]uint16, 1024)
			n := uint32(len(buf))
			if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
				p.path = windows.UTF16ToString(buf[:n])
			}
			var created, exited, kernel, user windows.Filetime
			if windows.GetProcessTimes(h, &created, &exited, &kernel, &user) == nil {
				p.started = time.Unix(0, created.Nanoseconds())
			}
			windows.CloseHandle(h)
		}
		out = append(out, p)
	}
	return out
}

func killProcess(pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return fmt.Errorf("open process %d: %w", pid, err)
	}
	defer windows.CloseHandle(h)
	if err := windows.TerminateProcess(h, 1); err != nil {
		return fmt.Errorf("stop process %d: %w", pid, err)
	}
	if ev, _ := windows.WaitForSingleObject(h, 5000); ev != windows.WAIT_OBJECT_0 {
		return fmt.Errorf("process %d did not exit", pid)
	}
	return nil
}

// ownServers returns the server processes started from the install directory.
func (a *App) ownServers() []process {
	var out []process
	for _, p := range findProcesses(serverExe) {
		if strings.EqualFold(p.path, filepath.Join(a.dir, serverExe)) {
			out = append(out, p)
		}
	}
	return out
}

// dialAddr turns a listen address into one that can be connected to.
func dialAddr(addr string) string {
	host, port, _ := net.SplitHostPort(addr)
	if ip := net.ParseIP(host); host == "" || host == "localhost" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func portOpen(addr string) bool {
	c, err := net.DialTimeout("tcp", dialAddr(addr), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// isOctopussy asks the config endpoint whether addr is really our server.
func isOctopussy(addr string) bool {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get("http://" + dialAddr(addr) + "/")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var body struct{ Versions []struct{ Name string } }
	return resp.StatusCode == http.StatusOK &&
		json.NewDecoder(resp.Body).Decode(&body) == nil &&
		len(body.Versions) > 0 && body.Versions[0].Name == "pc-prod"
}

// serverUp reports whether Octopussy answers on addr. The server logs every
// request, so once it has been identified, polling only checks the port.
func (a *App) serverUp(addr string, procs []process) bool {
	key := addr
	for _, p := range procs {
		key += fmt.Sprintf("|%d", p.pid)
	}
	a.mu.Lock()
	known := a.verified == key
	a.mu.Unlock()

	up := portOpen(addr) && (known || isOctopussy(addr))
	a.mu.Lock()
	defer a.mu.Unlock()
	if up {
		a.verified = key
	} else if known {
		a.verified = ""
	}
	return up
}

type serverStatus struct {
	// State is running, starting, stopped, blocked (another program holds the
	// port) or stale (alive, but not answering on the configured address).
	State        string `json:"state"`
	Addr         string `json:"addr"`
	Pid          uint32 `json:"pid"`
	UptimeSec    int64  `json:"uptimeSec"`
	External     bool   `json:"external"`
	NeedsRestart bool   `json:"needsRestart"`
	GamePort     bool   `json:"gamePort"`
}

func (a *App) serverStatus() serverStatus {
	s := a.currentSettings()
	procs := a.ownServers()
	st := serverStatus{State: "stopped", Addr: s.Addr, GamePort: gameCanReach(s.Addr)}
	up := a.serverUp(s.Addr, procs)
	if len(procs) > 0 {
		st.Pid = procs[0].pid
		if !procs[0].started.IsZero() {
			st.UptimeSec = int64(time.Since(procs[0].started).Seconds())
		}
	}
	a.mu.Lock()
	starting, applied := a.starting, a.applied
	a.mu.Unlock()
	switch {
	case up:
		st.State, st.External = "running", len(procs) == 0
		st.NeedsRestart = !st.External && applied != nil && !maps.Equal(applied, s.serverEnv(a.dir))
	case starting:
		st.State = "starting"
	case len(procs) > 0:
		st.State = "stale"
	case portOpen(s.Addr):
		st.State = "blocked"
	}
	return st
}

// gameCanReach: the patched game always calls http://127.0.0.1/ on port 80.
func gameCanReach(addr string) bool { return dialAddr(addr) == defaultAddr }

// startServer runs Octopussy.exe with the saved settings and waits until it
// answers. It is a no-op when the server is already up.
func (a *App) startServer() error {
	a.op.Lock()
	defer a.op.Unlock()
	return a.startServerLocked()
}

func (a *App) startServerLocked() error {
	s := a.currentSettings()
	procs := a.ownServers()
	if a.serverUp(s.Addr, procs) {
		return nil
	}
	if len(procs) > 0 {
		return fmt.Errorf("The server is running but does not answer on %s. Restart it.", s.Addr)
	}
	if portOpen(s.Addr) {
		return fmt.Errorf("Another program is already using %s. Close it, then start the server again.", s.Addr)
	}
	exe := filepath.Join(a.dir, serverExe)
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("%s was not found in %s. Run the installer again.", serverExe, a.dir)
	}
	env := s.serverEnv(a.dir)
	if key := env["OCTOPUSSY_JWT_KEY_FILE"]; key != "" {
		if err := ensureKey(key); err != nil {
			return fmt.Errorf("Could not create the signing key: %w", err)
		}
	}

	a.setStarting(true)
	defer a.setStarting(false)

	// The server only writes its own log file in dev mode; otherwise keep its
	// console output. Startup errors always go to stderr.
	if err := os.MkdirAll(filepath.Join(a.dir, "logs"), 0o755); err != nil {
		return err
	}
	name := "server-errors.log"
	if !s.Dev {
		name = "server-" + time.Now().Format("2006-01-02_15-04-05") + ".log"
	}
	logPath := filepath.Join(a.dir, "logs", name)
	out, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer out.Close()
	cmd := exec.Command(exe)
	cmd.Dir = a.dir
	cmd.Env = mergeEnv(os.Environ(), env)
	cmd.Stderr = out
	if !s.Dev {
		cmd.Stdout = out
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("Could not start %s: %w", serverExe, err)
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()

	deadline := time.After(15 * time.Second)
	for {
		select {
		case <-exited:
			b, _ := os.ReadFile(logPath)
			msg := strings.TrimSpace(ansi.ReplaceAllString(string(b), ""))
			return fmt.Errorf("The server stopped right after starting. %s", msg[max(0, len(msg)-400):])
		case <-deadline:
			return errors.New("The server did not answer within 15 seconds. Check the Logs page.")
		case <-time.After(200 * time.Millisecond):
			if a.serverUp(s.Addr, a.ownServers()) {
				a.mu.Lock()
				a.applied = env
				a.mu.Unlock()
				return nil
			}
		}
	}
}

func (a *App) setStarting(v bool) {
	a.mu.Lock()
	a.starting = v
	a.mu.Unlock()
}

func (a *App) stopServer() error {
	a.op.Lock()
	defer a.op.Unlock()
	return a.stopServerLocked()
}

func (a *App) stopServerLocked() error {
	procs := a.ownServers()
	if len(procs) == 0 && a.serverUp(a.currentSettings().Addr, procs) {
		return errors.New("This server was not started from the launcher's folder. Close it where you started it.")
	}
	for _, p := range procs {
		if err := killProcess(p.pid); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) restartServer() error {
	a.op.Lock()
	defer a.op.Unlock()
	if err := a.stopServerLocked(); err != nil {
		return err
	}
	return a.startServerLocked()
}

// withServerStopped runs fn while no server can be using the database, and
// keeps one from being started meanwhile.
func (a *App) withServerStopped(fn func() error) error {
	a.op.Lock()
	defer a.op.Unlock()
	procs := a.ownServers()
	if len(procs) > 0 || a.serverUp(a.currentSettings().Addr, procs) {
		return errors.New("Stop the server first.")
	}
	return fn()
}

func (a *App) launchGame(exe string, noServer bool) error {
	if _, err := os.Stat(exe); err != nil {
		return errors.New("007FirstLight.exe was not found. Set the game path in the launcher.")
	}
	if len(findProcesses(gameExe)) > 0 {
		return errors.New("007 First Light is already running.")
	}
	if !noServer {
		if addr := a.currentSettings().Addr; !gameCanReach(addr) {
			return fmt.Errorf("The game can only connect to %s, but the server is set to %s. Change it in Settings.", defaultAddr, addr)
		}
		if err := a.startServer(); err != nil {
			return err
		}
	}
	return launchPatched(exe)
}
