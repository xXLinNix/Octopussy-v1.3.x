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
			{"Title":"UI_Gadgets_G2GlassesGadget","Type":"gadget","UnlockableState":{"Id":"0801d362-036a-48c5-ad07-cf63be609c3f"}},
			{"Title":"UI_UNLOCKABLE_OUTFIT_FIT_FOR_A_KING_NAME","Type":"outfit","UnlockableState":{"Id":"18fdc1a7-6dac-41b7-a076-376606931e72"}},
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
	if added != 5 {
		t.Errorf("added = %d, want 5 baseline items", added)
	}

	unlockables, err := st.GetUnlockables(ctx, "user-1")
	if err != nil {
		t.Fatalf("get unlockables: %v", err)
	}
	owned := map[string]bool{}
	for _, u := range unlockables {
		owned[u.UnlockableId] = true
	}
	for _, id := range []string{
		"u-watch", "u-slot", "u-pistol",
		"0801d362-036a-48c5-ad07-cf63be609c3f", // G2 Glasses
		"18fdc1a7-6dac-41b7-a076-376606931e72", // Fit for a King
	} {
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

func TestGrantEligibleSlotsRequiresRankAndCheckpoint(t *testing.T) {
	st := openStore(t)
	ctx := context.Background()

	fsys := fstest.MapFS{
		"menu/mission_lists.json":  {Data: []byte(`[]`)},
		"menu/player_levels.json":  {Data: []byte(`{"XpThresholds":[3950,7900]}`)},
		"privacypolicy_pc_en.json": {Data: []byte(`{}`)},
		"missions/.keep":           {Data: []byte(``)},
		"challenges.json":          {Data: []byte(`[]`)},
		"unlockables.json": {Data: []byte(`[
			{"Title":"UI_UNLOCKABLE_GADGET_SLOT_DEFAULT_SLOT_DART_A_NAME","Type":"gadget_slot","IntelShop":false,"UnlockableState":{"Id":"u-slot-a"}},
			{"Title":"UI_UNLOCKABLE_GADGET_SLOT_NA_SLOT_DART_B_NAME","Type":"gadget_slot","IntelShop":false,"RequiredLevel":8,"RequiredCheckpoint":"Sunflower_Cine_Start","UnlockableState":{"Id":"u-slot-b"}},
			{"Title":"UI_UNLOCKABLE_GADGET_SLOT_NA_SLOT_DART_C_NAME","Type":"gadget_slot","IntelShop":false,"RequiredLevel":15,"RequiredCheckpoint":"Sunflower_Cine_Start","UnlockableState":{"Id":"u-slot-c"}},
			{"Title":"UI_UNLOCKABLE_GADGET_SLOT_SHOP_NAME","Type":"gadget_slot","IntelShop":true,"RequiredLevel":0,"UnlockableState":{"Id":"u-slot-shop"}}
		]`)},
	}
	gameContent, err := content.Load(fsys)
	if err != nil {
		t.Fatalf("load content: %v", err)
	}

	setRank := func(userId string, rank int) {
		t.Helper()
		user, err := st.GetUser(ctx, userId)
		if err != nil {
			t.Fatalf("get user: %v", err)
		}
		user.Rank = rank
		if err := st.UpdateUser(ctx, user); err != nil {
			t.Fatalf("update user: %v", err)
		}
	}
	ownedIds := func(userId string) map[string]bool {
		t.Helper()
		rows, err := st.GetUnlockables(ctx, userId)
		if err != nil {
			t.Fatalf("get unlockables: %v", err)
		}
		out := map[string]bool{}
		for _, row := range rows {
			out[row.UnlockableId] = true
		}
		return out
	}

	if err := st.EnsureUser(ctx, "low", "low", "steam", "1"); err != nil {
		t.Fatalf("ensure user: %v", err)
	}
	if err := st.SetCustomProfileData(ctx, "low", "CustomProfileCheckpoints", `{"data":["Sunflower_Cine_Start"]}`); err != nil {
		t.Fatalf("set checkpoints: %v", err)
	}
	setRank("low", 7)
	if added, err := GrantEligibleSlots(ctx, st, gameContent, "low"); err != nil || added != 0 {
		t.Fatalf("rank 7: added=%d err=%v, want 0", added, err)
	}
	if ownedIds("low")["u-slot-b"] {
		t.Error("slot B granted below its required rank")
	}

	setRank("low", 8)
	if added, err := GrantEligibleSlots(ctx, st, gameContent, "low"); err != nil || added != 1 {
		t.Fatalf("rank 8: added=%d err=%v, want 1", added, err)
	}
	if owned := ownedIds("low"); !owned["u-slot-b"] || owned["u-slot-c"] {
		t.Errorf("rank 8 owned = %v, want slot B only", owned)
	}

	setRank("low", 15)
	if added, err := GrantEligibleSlots(ctx, st, gameContent, "low"); err != nil || added != 1 {
		t.Fatalf("rank 15: added=%d err=%v, want 1", added, err)
	}
	if owned := ownedIds("low"); !owned["u-slot-b"] || !owned["u-slot-c"] || owned["u-slot-shop"] || owned["u-slot-a"] {
		t.Errorf("rank 15 owned = %v, want slots B and C only", owned)
	}

	if err := st.EnsureUser(ctx, "no-checkpoint", "no-cp", "steam", "2"); err != nil {
		t.Fatalf("ensure user: %v", err)
	}
	setRank("no-checkpoint", 15)
	if added, err := GrantEligibleSlots(ctx, st, gameContent, "no-checkpoint"); err != nil || added != 0 {
		t.Fatalf("no checkpoint: added=%d err=%v, want 0", added, err)
	}
	if owned := ownedIds("no-checkpoint"); len(owned) != 0 {
		t.Errorf("no-checkpoint owned = %v, want none", owned)
	}
}
