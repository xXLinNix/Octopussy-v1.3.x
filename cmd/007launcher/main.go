//go:build windows

// Command 007launcher is the desktop launcher for Octopussy: it runs the local
// server, starts 007 First Light pointed at it, and manages the profile
// database, settings and logs from a small local web UI.
//
// The game is normally launched suspended, patched in memory (Peacock-style)
// and resumed, leaving the exe on disk untouched. With -patch the exe is
// patched on disk instead (keeping a .bak).
//
// Patches:
//
//	P1  "https://{0}"            -> "http://{0}"            (URL scheme builder)
//	P2  "kconf.ioi-cloud.com"    -> "127.0.0.1"             (config host slot)
//
// Usage:
//
//	007Launcher.exe                 open the launcher window (same as -ui)
//	007Launcher.exe -launch         start Octopussy if needed and launch the game
//	007Launcher.exe -start-server   start Octopussy in the background and exit
//	007Launcher.exe -patch          patch the game exe on disk (creates .bak)
//	007Launcher.exe -check          report patch state
//	007Launcher.exe -restore        undo the on-disk patch
//	007Launcher.exe -hosts <mode>   add or remove the hosts block (needs admin)
//	007Launcher.exe -exe <path>     override the game exe path
//	007Launcher.exe -no-server      with -launch: do not start Octopussy
//
// Build with -ldflags "-H=windowsgui" so no console window opens.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

// version is overridden by the installer build (-X main.version=...).
var version = "1.4.1"

func main() {
	hasConsole := attachConsole()

	exePath := flag.String("exe", "", "path to 007FirstLight.exe")
	flag.Bool("ui", false, "open the launcher window (default)")
	doLaunch := flag.Bool("launch", false, "launch the game patched in memory")
	doStart := flag.Bool("start-server", false, "start the Octopussy server in the background and exit")
	doPatch := flag.Bool("patch", false, "patch the game exe on disk (keeps a .bak backup)")
	doCheck := flag.Bool("check", false, "report patch state and exit")
	doRestore := flag.Bool("restore", false, "undo the on-disk patch")
	hosts := flag.String("hosts", "", "add or remove the Octopussy block in the hosts file")
	noServer := flag.Bool("no-server", false, "do not try to start the Octopussy server")
	flag.Parse()

	self, err := os.Executable()
	if err != nil {
		fail(err)
	}
	app := newApp(filepath.Dir(self))
	exe := *exePath
	if exe == "" {
		exe = app.gamePath()
	}

	title := ""
	switch {
	case *doCheck:
		err = check(exe)
	case *doPatch:
		err = patchFile(exe)
	case *doRestore:
		err = restoreFile(exe)
	case *hosts != "":
		err = editHosts(hostsFile, *hosts)
	case *doStart:
		err = app.startServer()
	case *doLaunch, *exePath != "", *noServer:
		title = "007 First Light (Octopussy)"
		err = app.launchGame(exe, *noServer)
	default:
		title = "Octopussy Launcher"
		err = app.runUI()
	}
	if err != nil {
		if title != "" && !hasConsole {
			messageBox(title, err.Error())
		}
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "007Launcher:", err)
	os.Exit(1)
}
