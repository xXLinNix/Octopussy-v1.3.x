//go:build windows

package main

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type profile struct {
	Id            string     `json:"id"`
	Gamertag      string     `json:"gamertag"`
	XpEarned      int64      `json:"xp"`
	IntelCurrency int        `json:"intel"`
	Rank          int        `json:"rank"`
	Challenges    int64      `json:"challenges" gorm:"-"`
	Unlockables   int64      `json:"unlockables" gorm:"-"`
	Missions      int64      `json:"missions" gorm:"-"`
	Sessions      int64      `json:"sessions" gorm:"-"`
	LastPlayed    *time.Time `json:"lastPlayed" gorm:"-"`
}

type missionRow struct {
	MissionId      string `json:"missionId"`
	Completed      bool   `json:"completed"`
	CompletionTime string `json:"completionTime"`
}

type challengeRow struct {
	ChallengeId string `json:"challengeId"`
	Progress    int    `json:"progress" gorm:"column:progress_current"`
}

type profileDetail struct {
	profile
	MissionRows    []missionRow   `json:"missionRows"`
	ChallengeRows  []challengeRow `json:"challengeRows"`
	UnlockableRows []string       `json:"unlockableRows"`
}

type backup struct {
	Name string    `json:"name"`
	Size int64     `json:"size"`
	Time time.Time `json:"time"`
}

func (a *App) dbPath() string { return absPath(a.dir, a.currentSettings().DBPath) }

// withDB opens an existing database in the given SQLite URI mode (ro or rw).
func withDB(path, mode string, fn func(*gorm.DB) error) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	u := url.URL{Path: "/" + filepath.ToSlash(path)}
	dsn := "file://" + u.EscapedPath() + "?mode=" + mode + "&_pragma=busy_timeout(3000)&_pragma=foreign_keys(1)"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return err
	}
	conn, err := db.DB()
	if err != nil {
		return err
	}
	defer conn.Close()
	return fn(db)
}

// hasTable covers databases from before a migration added the table.
func hasTable(db *gorm.DB, name string) bool {
	var n int64
	db.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", name).Scan(&n)
	return n > 0
}

func fillCounts(db *gorm.DB, p *profile) error {
	for _, c := range []struct {
		table, where string
		dst          *int64
	}{
		{"user_challenges", "", &p.Challenges},
		{"user_unlockables", "", &p.Unlockables},
		{"user_mission_progressions", " AND completed", &p.Missions},
		{"user_sessions", "", &p.Sessions},
	} {
		if !hasTable(db, c.table) {
			continue
		}
		if err := db.Raw("SELECT count(*) FROM "+c.table+" WHERE user_id = ?"+c.where, p.Id).Scan(c.dst).Error; err != nil {
			return err
		}
	}
	if p.Sessions == 0 {
		return nil
	}
	var last struct{ CreatedAt time.Time }
	err := db.Raw("SELECT created_at FROM user_sessions WHERE user_id = ? ORDER BY created_at DESC LIMIT 1", p.Id).Scan(&last).Error
	if err == nil && !last.CreatedAt.IsZero() {
		p.LastPlayed = &last.CreatedAt
	}
	return err
}

// listProfiles returns every profile, most recently played first.
func listProfiles(path string) ([]profile, error) {
	out := []profile{}
	err := withDB(path, "ro", func(db *gorm.DB) error {
		if !hasTable(db, "users") {
			return nil
		}
		if err := db.Raw("SELECT id, gamertag, xp_earned, intel_currency, rank FROM users").Scan(&out).Error; err != nil {
			return err
		}
		for i := range out {
			if err := fillCounts(db, &out[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].LastPlayed, out[j].LastPlayed
		return a != nil && (b == nil || a.After(*b))
	})
	return out, err
}

func getProfile(path, id string) (*profileDetail, error) {
	d := &profileDetail{MissionRows: []missionRow{}, ChallengeRows: []challengeRow{}, UnlockableRows: []string{}}
	err := withDB(path, "ro", func(db *gorm.DB) error {
		if err := db.Raw("SELECT id, gamertag, xp_earned, intel_currency, rank FROM users WHERE id = ?", id).Scan(&d.profile).Error; err != nil {
			return err
		}
		if d.Id == "" {
			return errors.New("Profile not found.")
		}
		if err := fillCounts(db, &d.profile); err != nil {
			return err
		}
		if hasTable(db, "user_mission_progressions") {
			if err := db.Raw("SELECT mission_id, completed, completion_time FROM user_mission_progressions WHERE user_id = ? ORDER BY created_at", id).Scan(&d.MissionRows).Error; err != nil {
				return err
			}
		}
		if err := db.Raw("SELECT challenge_id, progress_current FROM user_challenges WHERE user_id = ? ORDER BY challenge_id", id).Scan(&d.ChallengeRows).Error; err != nil {
			return err
		}
		return db.Raw("SELECT unlockable_id FROM user_unlockables WHERE user_id = ? ORDER BY unlockable_id", id).Scan(&d.UnlockableRows).Error
	})
	if err != nil {
		return nil, err
	}
	return d, nil
}

// backupDB writes a consistent snapshot next to the database. VACUUM INTO is
// safe while the server is running, unlike copying the file.
func backupDB(path string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", errors.New("There is no database yet. It is created when the server first starts.")
	}
	base := path + ".bak-" + time.Now().Format("20060102-150405")
	dst := base
	for i := 2; ; i++ {
		if _, err := os.Stat(dst); err != nil {
			break
		}
		dst = fmt.Sprintf("%s-%d", base, i)
	}
	if err := withDB(path, "ro", func(db *gorm.DB) error { return db.Exec("VACUUM INTO ?", dst).Error }); err != nil {
		return "", fmt.Errorf("Backup failed: %w", err)
	}
	return filepath.Base(dst), nil
}

func listBackups(path string) ([]backup, error) {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	out := []backup{}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), filepath.Base(path)+".bak-") || !e.Type().IsRegular() {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, backup{e.Name(), fi.Size(), fi.ModTime()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out, nil
}

// restoreDB replaces the database with one of the listed backups, after
// backing up the current one. The server must be stopped.
func restoreDB(path, name string) (saved string, err error) {
	list, err := listBackups(path)
	if err != nil {
		return "", err
	}
	src := ""
	for _, b := range list {
		if b.Name == name {
			src = filepath.Join(filepath.Dir(path), b.Name)
		}
	}
	if src == "" {
		return "", errors.New("Backup not found.")
	}
	err = withDB(src, "ro", func(db *gorm.DB) error {
		var check string
		if err := db.Raw("PRAGMA quick_check(1)").Scan(&check).Error; err != nil {
			return err
		}
		if check != "ok" || !hasTable(db, "users") {
			return errors.New("it is not an intact Octopussy database")
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("This backup cannot be used: %w", err)
	}
	if _, err := os.Stat(path); err == nil {
		if saved, err = backupDB(path); err != nil {
			return "", err
		}
	}
	tmp := path + ".restore"
	if err := copyFile(src, tmp); err != nil {
		return "", err
	}
	// Sidecar files belong to the database being replaced.
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return saved, os.Rename(tmp, path)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// resetProfile clears part of a profile, or deletes it so the next login
// creates it afresh. It returns the name of the backup made first.
func resetProfile(path, id, what string) (string, error) {
	const missions = "DELETE FROM user_mission_progressions WHERE user_id = ?"
	var stmts []string
	switch what {
	case "missions":
		stmts = []string{missions}
	case "challenges":
		stmts = []string{"DELETE FROM user_challenges WHERE user_id = ?"}
	case "all":
		// Every other user table cascades.
		stmts = []string{missions, "DELETE FROM users WHERE id = ?"}
	default:
		return "", errors.New("Unknown reset type.")
	}
	saved, err := backupDB(path)
	if err != nil {
		return "", err
	}
	return saved, withDB(path, "rw", func(db *gorm.DB) error {
		return db.Transaction(func(tx *gorm.DB) error {
			for _, s := range stmts {
				if s == missions && !hasTable(tx, "user_mission_progressions") {
					continue
				}
				if err := tx.Exec(s, id).Error; err != nil {
					return err
				}
			}
			return nil
		})
	})
}
