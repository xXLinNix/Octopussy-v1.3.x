package seed

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/thepeacockproject/Octopussy/internal/content"
	"github.com/thepeacockproject/Octopussy/internal/persistence"
)

func testContent(t *testing.T) *content.Store {
	t.Helper()
	fsys := fstest.MapFS{
		"menu/mission_lists.json":  {Data: []byte(`[]`)},
		"menu/player_levels.json":  {Data: []byte(`{"XpThresholds":[3950,7900]}`)},
		"privacypolicy_pc_en.json": {Data: []byte(`{}`)},
		"missions/.keep":           {Data: []byte(``)},
		"challenges.json": {Data: []byte(`[
			{"Definition":{"Id":"c-story","Name":"STORY"},"State":{"Id":"c-story","ProgressMax":1},"KntDefinition":{"Id":"c-story","Tags":["story_pepper","category_progression"],"Rewards":{"Xp":0,"Intel":0,"Unlockables":["u-outfit"]}}},
			{"Definition":{"Id":"c-story2","Name":"STORY2"},"State":{"Id":"c-story2","ProgressMax":1},"KntDefinition":{"Id":"c-story2","Tags":["story_global"],"Rewards":{"Xp":100,"Intel":50,"Unlockables":[]}}},
			{"Definition":{"Id":"c-tacsim","Name":"TACSIM"},"State":{"Id":"c-tacsim","ProgressMax":1},"KntDefinition":{"Id":"c-tacsim","Tags":["pepper_ant","hard_xp_intel"],"Rewards":{"Xp":1000,"Intel":2000,"Unlockables":[]}}}
		]`)},
		"unlockables.json": {Data: []byte(`[{"Title":"Outfit","UnlockableState":{"Id":"u-outfit"}}]`)},
	}
	st, err := content.Load(fsys)
	if err != nil {
		t.Fatalf("load content: %v", err)
	}
	return st
}

func openStore(t *testing.T) *persistence.Store {
	t.Helper()
	st, err := persistence.Open(persistence.Config{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestFinishedCampaignSeedsStoryChallengesOnly(t *testing.T) {
	st := openStore(t)
	gameContent := testContent(t)
	ctx := context.Background()

	if err := st.EnsureUser(ctx, "user-1", "tester", "steam", "1"); err != nil {
		t.Fatalf("ensure user: %v", err)
	}

	res, err := FinishedCampaign(ctx, st, gameContent, "user-1")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if res.Challenges != 2 || res.Unlockables != 1 || res.Xp != 100 || res.Intel != 50 {
		t.Errorf("result = %+v, want 2 challenges, 1 unlockable, 100 xp, 50 intel", res)
	}

	challenges, err := st.GetChallenges(ctx, "user-1")
	if err != nil {
		t.Fatalf("get challenges: %v", err)
	}
	done := map[string]bool{}
	for _, c := range challenges {
		done[c.ChallengeId] = true
	}
	if !done["c-story"] || !done["c-story2"] {
		t.Errorf("story challenges not completed: %v", done)
	}
	if done["c-tacsim"] {
		t.Error("TacSim challenge must not be completed")
	}

	unlockables, err := st.GetUnlockables(ctx, "user-1")
	if err != nil {
		t.Fatalf("get unlockables: %v", err)
	}
	if len(unlockables) != 1 || unlockables[0].UnlockableId != "u-outfit" {
		t.Errorf("unlockables = %v, want [u-outfit]", unlockables)
	}

	user, err := st.GetUser(ctx, "user-1")
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if user.XPEarned != 100 || user.IntelCurrency != 50 {
		t.Errorf("user xp/intel = %d/%d, want 100/50", user.XPEarned, user.IntelCurrency)
	}
}

func TestFinishedCampaignIsIdempotent(t *testing.T) {
	st := openStore(t)
	gameContent := testContent(t)
	ctx := context.Background()

	if err := st.EnsureUser(ctx, "user-1", "tester", "steam", "1"); err != nil {
		t.Fatalf("ensure user: %v", err)
	}
	if _, err := FinishedCampaign(ctx, st, gameContent, "user-1"); err != nil {
		t.Fatalf("first seed: %v", err)
	}
	res, err := FinishedCampaign(ctx, st, gameContent, "user-1")
	if err != nil {
		t.Fatalf("second seed: %v", err)
	}
	if res.Challenges != 0 || res.Unlockables != 0 || res.Xp != 0 || res.Intel != 0 {
		t.Errorf("second run changed state: %+v", res)
	}
	user, _ := st.GetUser(ctx, "user-1")
	if user.XPEarned != 100 || user.IntelCurrency != 50 {
		t.Errorf("rewards granted twice: xp=%d intel=%d", user.XPEarned, user.IntelCurrency)
	}
}

func TestBaselineGrantsDefaultUnlockables(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()

	fsys := fstest.MapFS{
		"menu/mission_lists.json":  {Data: []byte(`[]`)},
		"menu/player_levels.json":  {Data: []byte(`{"XpThresholds":[3950,7900]}`)},
		"privacypolicy_pc_en.json": {Data: []byte(`{}`)},
		"missions/.keep":           {Data: []byte(``)},
		"challenges.json":          {Data: []byte(`[]`)},
		"unlockables.json": {Data: []byte(`[
			{"Title":"UI_UNLOCKABLE_GADGET_DEFAULT_WATCH_NAME","Type":"gadget","UnlockableState":{"Id":"u-watch"}},
			{"Title":"UI_UNLOCKABLE_GADGET_SLOT_DEFAULT_SLOT_DART_A_NAME","Type":"gadget_slot","UnlockableState":{"Id":"u-slot"}},
			{"Title":"UI_UNLOCKABLE_WEAPON_DEFAULT_SERVICE_PISTOL_NAME","Type":"weapon","UnlockableState":{"Id":"u-pistol"}},
			{"Title":"UI_UNLOCKABLE_GADGET_SLOT_NA_SLOT_DART_B_NAME","Type":"gadget_slot","UnlockableState":{"Id":"u-slot-b"}},
			{"Title":"UI_UNLOCKABLE_OUTFIT_CHALLENGE_LOTUS_OUTFIT_NAME","Type":"outfit","UnlockableState":{"Id":"u-outfit"}}
		]`)},
	}
	gameContent, err := content.Load(fsys)
	if err != nil {
		t.Fatalf("load content: %v", err)
	}

	if err := st.EnsureUser(ctx, "user-1", "tester", "steam", "1"); err != nil {
		t.Fatalf("ensure user: %v", err)
	}

	added, err := Baseline(ctx, st, gameContent, "user-1")
	if err != nil {
		t.Fatalf("baseline: %v", err)
	}
	if added != 3 {
		t.Errorf("added = %d, want 3 default items", added)
	}

	unlockables, err := st.GetUnlockables(ctx, "user-1")
	if err != nil {
		t.Fatalf("get unlockables: %v", err)
	}
	owned := map[string]bool{}
	for _, u := range unlockables {
		owned[u.UnlockableId] = true
	}
	for _, id := range []string{"u-watch", "u-slot", "u-pistol"} {
		if !owned[id] {
			t.Errorf("%s not granted", id)
		}
	}
	for _, id := range []string{"u-slot-b", "u-outfit"} {
		if owned[id] {
			t.Errorf("%s must not be granted as a default item", id)
		}
	}

	again, err := Baseline(ctx, st, gameContent, "user-1")
	if err != nil {
		t.Fatalf("second baseline: %v", err)
	}
	if again != 0 {
		t.Errorf("second run added %d, want 0", again)
	}
}
