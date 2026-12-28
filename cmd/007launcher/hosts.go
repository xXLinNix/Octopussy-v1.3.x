//go:build windows

package main

import (
	"errors"
	"os"
	"strings"
)

const (
	hostsFile  = `C:\Windows\System32\drivers\etc\hosts`
	hostsBegin = "# BEGIN Octopussy"
	hostsEnd   = "# END Octopussy"
)

var hostsNames = []string{"kconf.ioi-cloud.com", "knt.online", "pc-prod.knt.online", "kauth-dev.ioi-cloud.com"}

func hostsPresent(path string) bool {
	b, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(b), hostsBegin)
}

// removeHostsBlock drops the marked block, and only that. A block without an
// end marker is an error: everything after it would be lost otherwise.
func removeHostsBlock(s string) (string, error) {
	var out strings.Builder
	skipping := false
	for line := range strings.Lines(s) {
		switch {
		case strings.HasPrefix(line, hostsBegin):
			skipping = true
		case skipping && strings.HasPrefix(line, hostsEnd):
			skipping = false
		case !skipping:
			out.WriteString(line)
		}
	}
	if skipping {
		return "", errors.New("the Octopussy block in the hosts file has no end marker; edit the file by hand")
	}
	return out.String(), nil
}

func addHostsBlock(s string) string {
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\r\n"
	}
	s += hostsBegin + "\r\n"
	for _, h := range hostsNames {
		s += "127.0.0.1 " + h + "\r\n"
	}
	return s + hostsEnd + "\r\n"
}

// editHosts adds or removes the block in place (the file keeps its ACL).
func editHosts(path, mode string) error {
	if mode != "add" && mode != "remove" {
		return errors.New("-hosts must be add or remove")
	}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s, err := removeHostsBlock(string(b))
	if err != nil {
		return err
	}
	if mode == "add" {
		s = addHostsBlock(s)
	}
	if s == string(b) {
		return nil
	}
	bak := path + ".octopussy.bak"
	if _, err := os.Stat(bak); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(bak, b, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte(s), 0o644)
}
