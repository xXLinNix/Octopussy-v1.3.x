// Package seed fills a fresh profile with the online progression a finished
// campaign implies, using only what the campaign save proves: every story
// location was completed (checkpoints) and TacSim was never played.
package seed

import (
	"context"
	"os"
	"strings"

	"github.com/thepeacockproject/Octopussy/internal/content"
	"github.com/thepeacockproject/Octopussy/internal/persistence"
)

// EnvFinishedCampaign enables finished-campaign seeding for new profiles.
const EnvFinishedCampaign = "OCTOPUSSY_SEED_FINISHED_CAMPAIGN"

// FinishedCampaignEnabled reports whether seeding is enabled in the environment.
func FinishedCampaignEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvFinishedCampaign))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// Result reports what FinishedCampaign added.
type Result struct {
	Challenges  int
	Unlockables int
	Xp          int64
	Intel       int
}

// FinishedCampaign completes the campaign story challenges (every challenge
// tagged "story_*") for userId and grants their rewards. The story challenges
// pay no XP or Intel, only one outfit per location. TacSim and online
// challenges are left untouched because the save shows TacSim was never
// played. It is idempotent: challenges already completed are skipped.
func FinishedCampaign(ctx context.Context, st *persistence.Store, gameContent *content.Store, userId string) (Result, error) {
	var res Result

	existing, err := st.GetChallenges(ctx, userId)
	if err != nil {
		return res, err
	}
	done := make(map[string]bool, len(existing))
	for _, c := range existing {
		done[c.ChallengeId] = true
	}

	user, err := st.GetUser(ctx, userId)
	if err != nil {
		return res, err
	}

	for _, ch := range gameContent.Challenges() {
		if !isStory(ch) || done[ch.State.Id] {
			continue
		}

		_, created, err := st.CreateChallenge(ctx, userId, ch.State.Id)
		if err != nil {
			return res, err
		}
		if !created {
			continue
		}

		res.Challenges++
		for _, unlockable := range ch.KntDefinition.Rewards.Unlockables {
			if _, err := st.GetUnlockableById(ctx, userId, unlockable); err == nil {
				continue
			}
			if _, err := st.CreateUnlockable(ctx, userId, unlockable); err != nil {
				return res, err
			}
			res.Unlockables++
		}
		res.Xp += ch.KntDefinition.Rewards.Xp
		res.Intel += ch.KntDefinition.Rewards.Intel
	}

	if res.Xp != 0 || res.Intel != 0 {
		user.XPEarned += res.Xp
		user.IntelCurrency += res.Intel
		user.Rank = gameContent.LevelForXP(user.XPEarned)
		if err := st.UpdateUser(ctx, user); err != nil {
			return res, err
		}
	}

	return res, nil
}

// isStory reports whether the challenge belongs to the campaign story set.
func isStory(c content.Challenge) bool {
	for _, tag := range c.KntDefinition.Tags {
		if strings.HasPrefix(tag, "story_") {
			return true
		}
	}
	return false
}

// baselineGrantIDs are catalog items every profile owns even though their
// titles lack the _DEFAULT_ marker: the 1.4 G2 Glasses, and the promotional
// items whose real sources (Twitch drops, a HITMAN mission, friend invites)
// this server cannot provide.
var baselineGrantIDs = map[string]bool{
	"0801d362-036a-48c5-ad07-cf63be609c3f": true, // G2 Glasses
	"8f75c791-cc47-4f88-8242-7917fb53943f": true, // Hoarfrost
	"bfd2bbf5-cc13-449a-b8d6-d94764a90945": true, // The Wraith
	"18fdc1a7-6dac-41b7-a076-376606931e72": true, // Fit for a King
	"fcf2c21c-4765-426f-9269-5042601ec8f4": true, // Crewman's Outfit
}

// Baseline grants the items every profile owns from the start: the default
// gadget (the Q-Watch), its default gadget slots, the service pistol and the
// explicit baselineGrantIDs. It is idempotent, so it can run on every login
// and existing profiles pick the items up too.
func Baseline(ctx context.Context, st *persistence.Store, gameContent *content.Store, userId string) (int, error) {
	owned, err := st.GetUnlockables(ctx, userId)
	if err != nil {
		return 0, err
	}
	have := make(map[string]bool, len(owned))
	for _, u := range owned {
		have[u.UnlockableId] = true
	}

	added := 0
	for _, u := range gameContent.Unlockables() {
		id := u.UnlockableState.Id
		if have[id] || (!strings.Contains(u.Title, "_DEFAULT_") && !baselineGrantIDs[id]) {
			continue
		}
		if _, err := st.CreateUnlockable(ctx, userId, id); err != nil {
			return added, err
		}
		added++
	}

	return added, nil
}

// GrantEligibleSlots grants the non-default gadget slots (B and C) whose level
// and checkpoint requirements the profile has met. They are not sold in the
// Intel Shop and nothing else grants them. It is idempotent and is called at
// login and after a rank-up.
func GrantEligibleSlots(ctx context.Context, st *persistence.Store, gameContent *content.Store, userId string) (int, error) {
	user, err := st.GetUser(ctx, userId)
	if err != nil {
		return 0, err
	}
	profileData, err := st.GetCustomProfileData(ctx, userId)
	if err != nil {
		return 0, err
	}
	checkpoints := profileData["CustomProfileCheckpoints"]

	owned, err := st.GetUnlockables(ctx, userId)
	if err != nil {
		return 0, err
	}
	have := make(map[string]bool, len(owned))
	for _, u := range owned {
		have[u.UnlockableId] = true
	}

	added := 0
	for _, u := range gameContent.Unlockables() {
		if u.Type != "gadget_slot" || u.IntelShop || strings.Contains(u.Title, "_DEFAULT_") || have[u.UnlockableState.Id] {
			continue
		}
		if user.Rank < u.RequiredLevel {
			continue
		}
		if u.RequiredCheckpoint != "" && !strings.Contains(checkpoints, u.RequiredCheckpoint) {
			continue
		}
		if _, err := st.CreateUnlockable(ctx, userId, u.UnlockableState.Id); err != nil {
			return added, err
		}
		added++
	}

	return added, nil
}
