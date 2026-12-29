//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProfileRegistryDefaultsAndNames(t *testing.T) {
	dir := t.TempDir()
	reg, err := loadProfileRegistry(dir, "custom.db")
	if err != nil {
		t.Fatal(err)
	}
	slot, ok := reg.activeSlot()
	if !ok || slot.ID != "default" || slot.Name != "Main" || slot.File != "custom.db" {
		t.Fatalf("default registry = %+v", reg)
	}
	if _, err := reg.validateName("  ", ""); err == nil {
		t.Error("accepted an empty name")
	}
	if _, err := reg.validateName("main", ""); err == nil {
		t.Error("accepted a duplicate name")
	}
	if name, err := reg.validateName("  Alt  ", ""); err != nil || name != "Alt" {
		t.Errorf("validateName = %q, %v", name, err)
	}
	reg.Profiles = append(reg.Profiles, profileSlot{ID: "p2", Name: "Alt", File: "profiles/p2.db"})
	if err := saveProfileRegistry(dir, reg); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadProfileRegistry(dir, "ignored.db")
	if err != nil || len(loaded.Profiles) != 2 || loaded.Active != "default" {
		t.Fatalf("loaded = %+v, %v", loaded, err)
	}
}

func newSlotTestApp(t *testing.T, users ...string) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	a := newApp(dir)
	a.settings = Settings{Addr: freeAddr(t), DBPath: "octopussy.db", Theme: "system"}
	if err := copyFile(seedDB(t, users...), filepath.Join(dir, "octopussy.db")); err != nil {
		t.Fatal(err)
	}
	return a, dir
}

func TestProfileSlotLifecycle(t *testing.T) {
	a, dir := newSlotTestApp(t, "u1", "u2")

	list := a.listProfileSlots()
	if len(list.Profiles) != 1 || list.Active != "default" {
		t.Fatalf("initial slots = %+v", list)
	}
	main := list.Profiles[0]
	if !main.Active || !main.Exists || main.Gamertag != "Bond-u1" || main.Users != 2 {
		t.Errorf("main slot = %+v", main)
	}

	empty, err := a.createProfileSlot("Test")
	if err != nil {
		t.Fatal(err)
	}
	if empty.Active || empty.Exists || empty.File != "profiles/"+empty.ID+".db" {
		t.Errorf("new slot = %+v", empty)
	}
	if _, err := a.createProfileSlot("test"); err == nil {
		t.Error("created a profile with a duplicate name")
	}

	copied, err := a.duplicateProfileSlot("default", "Main copy")
	if err != nil {
		t.Fatal(err)
	}
	if list, err := listProfiles(absPath(dir, copied.File)); err != nil || len(list) != 2 {
		t.Errorf("duplicated DB profiles = %+v, %v", list, err)
	}
	if _, err := a.duplicateProfileSlot(empty.ID, "Empty copy"); err == nil {
		t.Error("duplicated a profile with no database file")
	}

	renamed, err := a.renameProfileSlot(copied.ID, "Main copy 2")
	if err != nil || renamed.Name != "Main copy 2" {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	if _, err := a.renameProfileSlot(copied.ID, "Test"); err == nil {
		t.Error("renamed to an existing name")
	}

	if _, err := a.switchProfileSlot(empty.ID); err != nil {
		t.Fatal(err)
	}
	if got := a.currentSettings().DBPath; got != empty.File {
		t.Errorf("DBPath after switch = %q, want %q", got, empty.File)
	}
	if got := a.dbPath(); got != absPath(dir, empty.File) {
		t.Errorf("dbPath() = %q", got)
	}
	if saved, err := loadSettings(dir); err != nil || saved.DBPath != empty.File {
		t.Errorf("saved settings DBPath = %q, %v", saved.DBPath, err)
	}
	if reg, err := loadProfileRegistry(dir, "octopussy.db"); err != nil || reg.Active != empty.ID {
		t.Errorf("saved registry = %+v, %v", reg, err)
	}

	if _, err := a.switchProfileSlot(copied.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := listProfiles(a.dbPath()); err != nil || len(list) != 2 {
		t.Errorf("switched duplicated profile = %+v, %v", list, err)
	}

	if _, err := a.deleteProfileSlot(copied.ID); err == nil {
		t.Error("deleted the active profile")
	}
	if _, err := a.switchProfileSlot("default"); err != nil {
		t.Fatal(err)
	}

	backups, err := filepath.Glob(absPath(dir, copied.File) + ".bak-*")
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 0 {
		t.Fatalf("unexpected backup before delete: %v", backups)
	}
	res, err := a.deleteProfileSlot(copied.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res["backup"] == "" {
		t.Error("delete did not make a backup")
	}
	if _, err := os.Stat(absPath(dir, copied.File)); !os.IsNotExist(err) {
		t.Errorf("deleted profile file still exists: %v", err)
	}
	backups, _ = filepath.Glob(absPath(dir, copied.File) + ".bak-*")
	if len(backups) != 1 {
		t.Errorf("backups after delete = %v", backups)
	}
	if _, err := a.deleteProfileSlot(empty.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.deleteProfileSlot("default"); err == nil {
		t.Error("deleted the last profile")
	}
}

func TestSlotRoutes(t *testing.T) {
	a, srv := testApp(t)
	if err := copyFile(seedDB(t, "u1"), a.dbPath()); err != nil {
		t.Fatal(err)
	}

	code, body := call(t, "GET", srv.URL+"/api/slots", "", nil)
	if code != 200 {
		t.Fatalf("GET /api/slots: %d %s", code, body)
	}
	var list profileSlotList
	if err := json.Unmarshal([]byte(body), &list); err != nil || len(list.Profiles) != 1 || list.Active != "default" {
		t.Fatalf("slots = %+v, %v (%s)", list, err, body)
	}

	code, body = call(t, "POST", srv.URL+"/api/slots/create", `{"name":"Alt"}`, nil)
	if code != 200 {
		t.Fatalf("create: %d %s", code, body)
	}
	var created profileSlotView
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.Name != "Alt" {
		t.Fatalf("created = %+v, %v", created, err)
	}
	code, body = call(t, "POST", srv.URL+"/api/slots/rename", fmt.Sprintf(`{"id":%q,"name":"Alt 2"}`, created.ID), nil)
	if code != 200 || !strings.Contains(body, "Alt 2") {
		t.Fatalf("rename: %d %s", code, body)
	}
	code, body = call(t, "POST", srv.URL+"/api/slots/switch", fmt.Sprintf(`{"id":%q}`, created.ID), nil)
	if code != 200 {
		t.Fatalf("switch: %d %s", code, body)
	}
	code, body = call(t, "GET", srv.URL+"/api/slots", "", nil)
	if code != 200 {
		t.Fatalf("GET slots after switch: %d %s", code, body)
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil || list.Active != created.ID {
		t.Errorf("active after switch = %q (%s)", list.Active, body)
	}
	code, body = call(t, "POST", srv.URL+"/api/slots/delete", `{"id":"default"}`, nil)
	if code != 200 {
		t.Fatalf("delete: %d %s", code, body)
	}
}
