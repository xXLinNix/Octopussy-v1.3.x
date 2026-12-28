//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	gameExeRel     = `Retail\007FirstLight.exe`
	steamGameRel   = `steamapps\common\007 First Light\` + gameExeRel
	steamUninstall = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Steam App 3768760`
	epicManifests  = `C:\ProgramData\Epic\EpicGamesLauncher\Data\Manifests`
)

var defaultGameExes = []string{
	`C:\Games\007 First Light\` + gameExeRel,
	`C:\Program Files (x86)\Steam\` + steamGameRel,
	`C:\Program Files\Epic Games\007 First Light\` + gameExeRel,
}

var vdfPath = regexp.MustCompile(`"path"\s+"((?:[^"\\]|\\.)*)"`)

// steamLibraries returns the library folders listed in libraryfolders.vdf.
func steamLibraries(steamDir string) []string {
	b, err := os.ReadFile(filepath.Join(steamDir, `steamapps\libraryfolders.vdf`))
	if err != nil {
		return nil
	}
	var out []string
	for _, m := range vdfPath.FindAllStringSubmatch(string(b), -1) {
		out = append(out, strings.ReplaceAll(m[1], `\\`, `\`))
	}
	return out
}

// epicInstalls returns the install folders of Epic manifests for the game.
func epicInstalls(manifestDir string) []string {
	files, _ := filepath.Glob(filepath.Join(manifestDir, "*.item"))
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(b), "007 First Light") {
			continue
		}
		var m struct{ InstallLocation string }
		if json.Unmarshal(b, &m) == nil && m.InstallLocation != "" {
			out = append(out, m.InstallLocation)
		}
	}
	return out
}

// existingExes keeps the candidates that exist, without duplicates.
func existingExes(candidates []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, c := range candidates {
		c = filepath.Clean(c)
		key := strings.ToLower(c)
		if fi, err := os.Stat(c); err != nil || fi.IsDir() || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

// detectGames looks for installed copies of the game, best match first: the
// Steam uninstall entry, Steam libraries, Epic manifests, default folders.
func detectGames() []string {
	var c []string
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		if v := regString(root, steamUninstall, "InstallLocation"); v != "" {
			c = append(c, filepath.Join(v, gameExeRel))
		}
	}
	for _, steam := range []string{
		regString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"),
		regString(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"),
	} {
		if steam == "" {
			continue
		}
		c = append(c, filepath.Join(steam, steamGameRel))
		for _, lib := range steamLibraries(steam) {
			c = append(c, filepath.Join(lib, steamGameRel))
		}
	}
	for _, dir := range epicInstalls(epicManifests) {
		c = append(c, filepath.Join(dir, gameExeRel))
	}
	return existingExes(append(c, defaultGameExes...))
}

func regString(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return v
}
