//go:build windows

package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultAddr = "127.0.0.1:80"

// Settings is the user configuration stored in launcher.json. Paths may be
// relative to the install directory.
type Settings struct {
	Addr         string `json:"addr"`
	Seed         bool   `json:"seed"`
	Dev          bool   `json:"dev"`
	StableKey    bool   `json:"stableKey"`
	DBPath       string `json:"dbPath"`
	BlobsDir     string `json:"blobsDir"`
	Tray         bool   `json:"tray"`
	Theme        string `json:"theme"`
	CheckUpdates bool   `json:"checkUpdates"`
}

// defaultSettings takes over what the installer wrote to the environment. The
// installer deletes the seed variable when that task is unticked, so once
// OCTOPUSSY_ADDR is present a missing seed variable means "off".
func defaultSettings(getenv func(string) string) Settings {
	s := Settings{
		Addr:         defaultAddr,
		Seed:         getenv("OCTOPUSSY_ADDR") == "",
		Dev:          true,
		DBPath:       "octopussy.db",
		Theme:        "system",
		CheckUpdates: true,
	}
	if v := getenv("OCTOPUSSY_ADDR"); v != "" {
		s.Addr = v
	}
	switch strings.ToLower(strings.TrimSpace(getenv("OCTOPUSSY_SEED_FINISHED_CAMPAIGN"))) {
	case "":
	case "1", "true", "yes", "on":
		s.Seed = true
	default:
		s.Seed = false
	}
	return s
}

func loadSettings(dir string) (Settings, error) {
	s := defaultSettings(os.Getenv)
	b, err := os.ReadFile(filepath.Join(dir, "launcher.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	loaded := s
	if err := json.Unmarshal(b, &loaded); err != nil {
		return s, fmt.Errorf("launcher.json could not be read, so default settings are in use: %w", err)
	}
	return loaded, nil
}

func saveSettings(dir string, s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, "launcher.json"), append(b, '\n'))
}

func (s *Settings) validate(dir string) error {
	s.Addr = strings.TrimSpace(s.Addr)
	s.DBPath = strings.TrimSpace(s.DBPath)
	s.BlobsDir = strings.TrimSpace(s.BlobsDir)

	host, port, err := net.SplitHostPort(s.Addr)
	if err != nil {
		return errors.New("Server address must look like 127.0.0.1:80.")
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return errors.New("Server port must be between 1 and 65535.")
	}
	if host != "" && host != "localhost" && net.ParseIP(host) == nil {
		return errors.New("Server host must be an IP address or localhost.")
	}
	if s.DBPath == "" {
		s.DBPath = "octopussy.db"
	}
	if strings.ContainsAny(s.DBPath, `?*"<>|`) {
		return errors.New("Database path contains characters that are not allowed.")
	}
	db := absPath(dir, s.DBPath)
	if fi, err := os.Stat(filepath.Dir(db)); err != nil || !fi.IsDir() {
		return fmt.Errorf("Database folder does not exist: %s", filepath.Dir(db))
	}
	if fi, err := os.Stat(db); err == nil && fi.IsDir() {
		return errors.New("Database path is a folder. It must be a file.")
	}
	if s.BlobsDir != "" {
		if fi, err := os.Stat(absPath(dir, s.BlobsDir)); err != nil || !fi.IsDir() {
			return fmt.Errorf("Blob folder does not exist: %s", s.BlobsDir)
		}
	}
	switch s.Theme {
	case "system", "light", "dark":
		return nil
	}
	return errors.New("Theme must be system, light or dark.")
}

func absPath(dir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(dir, p)
}

// serverEnv is what the server child process gets on top of the inherited
// environment. An empty value removes the variable.
func (s Settings) serverEnv(dir string) map[string]string {
	env := map[string]string{
		"OCTOPUSSY_ADDR":                   s.Addr,
		"OCTOPUSSY_DEV":                    strconv.FormatBool(s.Dev),
		"OCTOPUSSY_SEED_FINISHED_CAMPAIGN": strconv.FormatBool(s.Seed),
		"OCTOPUSSY_DB":                     absPath(dir, s.DBPath),
		"OCTOPUSSY_BLOBS_DIR":              "",
		"OCTOPUSSY_JWT_KEY_FILE":           "",
	}
	if s.BlobsDir != "" {
		env["OCTOPUSSY_BLOBS_DIR"] = absPath(dir, s.BlobsDir)
	}
	if s.StableKey {
		env["OCTOPUSSY_JWT_KEY_FILE"] = filepath.Join(dir, "jwt-key.pem")
	}
	return env
}

// mergeEnv overlays set on base, dropping variables whose new value is empty.
// Names compare case-insensitively, as Windows does.
func mergeEnv(base []string, set map[string]string) []string {
	var out []string
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if _, managed := set[strings.ToUpper(k)]; !managed {
			out = append(out, kv)
		}
	}
	for k, v := range set {
		if v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// ensureKey creates the RSA signing key once and leaves an existing one alone.
func ensureKey(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}
	return os.WriteFile(path, pem.EncodeToMemory(block), 0o600)
}
