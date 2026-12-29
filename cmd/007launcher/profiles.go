//go:build windows

package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"
)

const (
	profileRegistryFile = "profiles.json"
	profilesDirName     = "profiles"
)

// profileSlot is one switchable save database. File is relative to the install
// folder unless it is absolute; the default profile keeps the legacy
// octopussy.db path so existing progress and backups stay in place.
type profileSlot struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	File string `json:"file"`
}

type profileRegistry struct {
	Active   string        `json:"active"`
	Profiles []profileSlot `json:"profiles"`
}

type profileSlotView struct {
	profileSlot
	Active        bool       `json:"active"`
	Exists        bool       `json:"exists"`
	Gamertag      string     `json:"gamertag"`
	Rank          int        `json:"rank"`
	XpEarned      int64      `json:"xp"`
	IntelCurrency int        `json:"intel"`
	Challenges    int64      `json:"challenges"`
	Unlockables   int64      `json:"unlockables"`
	Missions      int64      `json:"missions"`
	LastPlayed    *time.Time `json:"lastPlayed"`
	Users         int        `json:"users"`
	Error         string     `json:"error,omitempty"`
}

type profileSlotList struct {
	Active   string            `json:"active"`
	Profiles []profileSlotView `json:"profiles"`
}

func defaultProfileRegistry(legacyDBPath string) profileRegistry {
	file := strings.TrimSpace(legacyDBPath)
	if file == "" {
		file = "octopussy.db"
	}
	slot := profileSlot{ID: "default", Name: "Main", File: file}
	return profileRegistry{Active: slot.ID, Profiles: []profileSlot{slot}}
}

func loadProfileRegistry(dir, legacyDBPath string) (profileRegistry, error) {
	raw, err := os.ReadFile(filepath.Join(dir, profileRegistryFile))
	if errors.Is(err, os.ErrNotExist) {
		return defaultProfileRegistry(legacyDBPath), nil
	}
	if err != nil {
		return defaultProfileRegistry(legacyDBPath), err
	}
	var reg profileRegistry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return defaultProfileRegistry(legacyDBPath), fmt.Errorf("profiles.json could not be read: %w", err)
	}
	reg.normalize(legacyDBPath)
	return reg, nil
}

func (r *profileRegistry) normalize(legacyDBPath string) {
	seen := make(map[string]bool, len(r.Profiles))
	out := make([]profileSlot, 0, len(r.Profiles))
	for _, s := range r.Profiles {
		s.ID = strings.TrimSpace(s.ID)
		s.Name = strings.TrimSpace(s.Name)
		s.File = strings.TrimSpace(s.File)
		if s.ID == "" || s.File == "" || seen[s.ID] {
			continue
		}
		if s.Name == "" {
			s.Name = "Profile"
		}
		seen[s.ID] = true
		out = append(out, s)
	}
	if len(out) == 0 {
		*r = defaultProfileRegistry(legacyDBPath)
		return
	}
	r.Profiles = out
	if !seen[r.Active] {
		r.Active = out[0].ID
	}
}

func saveProfileRegistry(dir string, reg profileRegistry) error {
	b, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, profileRegistryFile), append(b, '\n'))
}

func (r profileRegistry) clone() profileRegistry {
	r.Profiles = append([]profileSlot(nil), r.Profiles...)
	return r
}

func (r profileRegistry) index(id string) int {
	for i, s := range r.Profiles {
		if s.ID == id {
			return i
		}
	}
	return -1
}

func (r profileRegistry) activeSlot() (profileSlot, bool) {
	if i := r.index(r.Active); i >= 0 {
		return r.Profiles[i], true
	}
	if len(r.Profiles) > 0 {
		return r.Profiles[0], true
	}
	return profileSlot{}, false
}

func (r profileRegistry) validateName(name, exceptID string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("Enter a profile name.")
	}
	if len([]rune(name)) > 64 {
		return "", errors.New("Profile names can be at most 64 characters.")
	}
	for _, c := range name {
		if unicode.IsControl(c) {
			return "", errors.New("Profile names cannot contain control characters.")
		}
	}
	for _, s := range r.Profiles {
		if s.ID != exceptID && strings.EqualFold(s.Name, name) {
			return "", errors.New("A profile with that name already exists.")
		}
	}
	return name, nil
}

func newProfileID(r profileRegistry) (string, error) {
	for range 10 {
		b := make([]byte, 4)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		id := hex.EncodeToString(b)
		if r.index(id) < 0 {
			return id, nil
		}
	}
	return "", errors.New("Could not make a profile ID. Try again.")
}

func newProfileFile(id string) string {
	return filepath.ToSlash(filepath.Join(profilesDirName, id+".db"))
}

func (a *App) slotView(slot profileSlot, active bool) profileSlotView {
	v := profileSlotView{profileSlot: slot, Active: active}
	path := absPath(a.dir, slot.File)
	if _, err := os.Stat(path); err != nil {
		return v
	}
	v.Exists = true
	list, err := listProfiles(path)
	if err != nil {
		v.Error = err.Error()
		return v
	}
	v.Users = len(list)
	if len(list) > 0 {
		p := list[0]
		v.Gamertag, v.Rank, v.XpEarned, v.IntelCurrency = p.Gamertag, p.Rank, p.XpEarned, p.IntelCurrency
		v.Challenges, v.Unlockables, v.Missions, v.LastPlayed = p.Challenges, p.Unlockables, p.Missions, p.LastPlayed
	}
	return v
}

func (a *App) activeSlot() (profileSlot, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.slots.activeSlot()
}

func (a *App) listProfileSlots() profileSlotList {
	a.mu.Lock()
	reg := a.slots.clone()
	a.mu.Unlock()
	out := profileSlotList{Active: reg.Active, Profiles: make([]profileSlotView, 0, len(reg.Profiles))}
	for _, s := range reg.Profiles {
		out.Profiles = append(out.Profiles, a.slotView(s, s.ID == reg.Active))
	}
	return out
}

func (a *App) createProfileSlot(name string) (profileSlotView, error) {
	a.op.Lock()
	defer a.op.Unlock()

	a.mu.Lock()
	reg := a.slots.clone()
	a.mu.Unlock()
	name, err := reg.validateName(name, "")
	if err != nil {
		return profileSlotView{}, err
	}
	id, err := newProfileID(reg)
	if err != nil {
		return profileSlotView{}, err
	}
	if err := os.MkdirAll(filepath.Join(a.dir, profilesDirName), 0o755); err != nil {
		return profileSlotView{}, err
	}
	slot := profileSlot{ID: id, Name: name, File: newProfileFile(id)}
	reg.Profiles = append(reg.Profiles, slot)
	if err := saveProfileRegistry(a.dir, reg); err != nil {
		return profileSlotView{}, err
	}
	a.mu.Lock()
	a.slots = reg
	a.mu.Unlock()
	return a.slotView(slot, slot.ID == reg.Active), nil
}

func (a *App) duplicateProfileSlot(id, name string) (profileSlotView, error) {
	a.op.Lock()
	defer a.op.Unlock()

	a.mu.Lock()
	reg := a.slots.clone()
	a.mu.Unlock()
	i := reg.index(id)
	if i < 0 {
		return profileSlotView{}, errors.New("Profile not found.")
	}
	name, err := reg.validateName(name, "")
	if err != nil {
		return profileSlotView{}, err
	}
	newID, err := newProfileID(reg)
	if err != nil {
		return profileSlotView{}, err
	}
	if err := os.MkdirAll(filepath.Join(a.dir, profilesDirName), 0o755); err != nil {
		return profileSlotView{}, err
	}
	src := absPath(a.dir, reg.Profiles[i].File)
	slot := profileSlot{ID: newID, Name: name, File: newProfileFile(newID)}
	dst := absPath(a.dir, slot.File)
	if err := duplicateDB(src, dst); err != nil {
		return profileSlotView{}, err
	}
	reg.Profiles = append(reg.Profiles, slot)
	if err := saveProfileRegistry(a.dir, reg); err != nil {
		os.Remove(dst)
		return profileSlotView{}, err
	}
	a.mu.Lock()
	a.slots = reg
	a.mu.Unlock()
	return a.slotView(slot, slot.ID == reg.Active), nil
}

func (a *App) renameProfileSlot(id, name string) (profileSlotView, error) {
	a.op.Lock()
	defer a.op.Unlock()

	a.mu.Lock()
	reg := a.slots.clone()
	a.mu.Unlock()
	i := reg.index(id)
	if i < 0 {
		return profileSlotView{}, errors.New("Profile not found.")
	}
	name, err := reg.validateName(name, id)
	if err != nil {
		return profileSlotView{}, err
	}
	reg.Profiles[i].Name = name
	if err := saveProfileRegistry(a.dir, reg); err != nil {
		return profileSlotView{}, err
	}
	a.mu.Lock()
	a.slots = reg
	a.mu.Unlock()
	return a.slotView(reg.Profiles[i], reg.Profiles[i].ID == reg.Active), nil
}

func (a *App) deleteProfileSlot(id string) (map[string]string, error) {
	a.op.Lock()
	defer a.op.Unlock()

	a.mu.Lock()
	reg := a.slots.clone()
	a.mu.Unlock()
	i := reg.index(id)
	if i < 0 {
		return nil, errors.New("Profile not found.")
	}
	if id == reg.Active {
		return nil, errors.New("Switch to another profile before deleting this one.")
	}
	if len(reg.Profiles) <= 1 {
		return nil, errors.New("You cannot delete the only profile.")
	}
	slot := reg.Profiles[i]
	path := absPath(a.dir, slot.File)
	backupName := ""
	if _, err := os.Stat(path); err == nil {
		name, err := backupDB(path)
		if err != nil {
			return nil, fmt.Errorf("Could not back up the profile before deleting it: %w", err)
		}
		backupName = name
	}
	reg.Profiles = append(reg.Profiles[:i], reg.Profiles[i+1:]...)
	if err := saveProfileRegistry(a.dir, reg); err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.slots = reg
	a.mu.Unlock()
	for _, suffix := range []string{"", "-journal", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return map[string]string{"backup": backupName}, fmt.Errorf("Profile removed from the launcher, but its file could not be deleted: %w", err)
		}
	}
	return map[string]string{"backup": backupName}, nil
}

func (a *App) switchProfileSlot(id string) (map[string]any, error) {
	a.op.Lock()
	defer a.op.Unlock()

	a.mu.Lock()
	oldReg := a.slots.clone()
	reg := oldReg.clone()
	i := reg.index(id)
	if i < 0 {
		a.mu.Unlock()
		return nil, errors.New("Profile not found.")
	}
	slot := reg.Profiles[i]
	if reg.Active == id {
		a.mu.Unlock()
		return map[string]any{"restarted": false}, nil
	}
	s := a.settings
	s.DBPath = slot.File
	a.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(absPath(a.dir, slot.File)), 0o755); err != nil {
		return nil, err
	}
	if err := s.validate(a.dir); err != nil {
		return nil, err
	}
	procs := a.ownServers()
	up := a.serverUp(s.Addr, procs)
	if up && len(procs) == 0 {
		return nil, errors.New("The server was started outside the launcher. Close it before switching profiles.")
	}
	wasRunning := len(procs) > 0 || up
	if wasRunning {
		if err := a.stopServerLocked(); err != nil {
			return nil, err
		}
	}
	reg.Active = id
	if err := saveProfileRegistry(a.dir, reg); err != nil {
		return nil, err
	}
	if err := saveSettings(a.dir, s); err != nil {
		_ = saveProfileRegistry(a.dir, oldReg)
		return nil, err
	}
	a.mu.Lock()
	a.slots = reg
	a.settings = s
	a.mu.Unlock()

	if wasRunning {
		if err := a.startServerLocked(); err != nil {
			return nil, fmt.Errorf("Profile switched, but the server did not restart: %w", err)
		}
	}
	return map[string]any{"restarted": wasRunning}, nil
}

// duplicateDB copies a SQLite database with VACUUM INTO, which is safe while
// the server is reading the source.
func duplicateDB(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("This profile has no saved data yet.")
		}
		return err
	}
	_ = os.Remove(dst)
	err := withDB(src, "ro", func(db *gorm.DB) error {
		var check string
		if err := db.Raw("PRAGMA quick_check(1)").Scan(&check).Error; err != nil {
			return err
		}
		if check != "ok" {
			return errors.New("it is not an intact Octopussy database")
		}
		return db.Exec("VACUUM INTO ?", dst).Error
	})
	if err != nil {
		_ = os.Remove(dst)
		return fmt.Errorf("Could not duplicate the profile: %w", err)
	}
	return nil
}
