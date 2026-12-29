package services

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/thepeacockproject/Octopussy/internal/api/shared"
	"github.com/thepeacockproject/Octopussy/internal/content"
	"github.com/thepeacockproject/Octopussy/internal/seed"
)

type intelAndRank struct {
	Intel int `json:"Intel"`
	Rank  int `json:"Rank"`
}

type stopSessionRequest struct {
	GameTime     float64      `json:"gameTime"`
	Score        int          `json:"score"`
	SessionId    string       `json:"sessionId"`
	ScoreDetails scoreDetails `json:"scoreDetails"`
}

type stopSessionResponse struct {
	SessionId              string             `json:"SessionId"`
	Rewards                stopSessionRewards `json:"Rewards"`
	AnyChallengesCompleted bool               `json:"AnyChallengesCompleted"`
	MissionId              string             `json:"MissionId"`
	TotalRewards           stopSessionRewards `json:"TotalRewards"`
	// CompletionTime is the 1.3.x name; game 1.4 reads GameTime. Both carry
	// the session's elapsed time in seconds.
	CompletionTime      float64                      `json:"CompletionTime"`
	GameTime            float64                      `json:"GameTime"`
	SessionProgression  stopSessionProgression       `json:"SessionProgression"`
	StopReason          int                          `json:"StopReason"`
	MissionType         any                          `json:"MissionType"`
	MissionTier         int                          `json:"MissionTier"`
	MissionProgressions []content.MissionProgression `json:"MissionProgressions"`
	Score               int                          `json:"Score"`
	ScoreDetails        *scoreDetails                `json:"ScoreDetails"`
	ScoreDetailsDiff    *scoreDetails                `json:"ScoreDetailsDiff"`
	PreviousScore       int                          `json:"PreviousScore"`
}

type scoreDetails struct {
	Time      int `json:"Time"`
	Precision int `json:"Precision"`
	Flair     int `json:"Flair"`
}

type stopSessionRewards struct {
	Xp          int64    `json:"Xp"`
	Intel       int      `json:"Intel"`
	Unlockables []string `json:"Unlockables"` // TODO: THIS TYPE IS ALMOST CERTAINLY WRONG!!
}

type stopSessionProgressionItem struct {
	Xp    int64 `json:"Xp"`
	Level int   `json:"Level"`
	Intel int   `json:"Intel"`
}

type stopSessionProgression struct {
	Old stopSessionProgressionItem `json:"Old"`
	New stopSessionProgressionItem `json:"New"`
}

type getForPlayRequest struct {
	MissionId string `json:"missionId"`
}

type getForPlayStatic struct {
	Mission content.Mission
}

type getForPlayDynamic struct {
	NewSessionId  string                 `json:"NewSessionId"`
	SessionResult interface{}            `json:"SessionResult"`
	Progression   *getForPlayProgression `json:"Progression"`
}

type getForPlayProgression struct {
	Group *getForPlayGroupProgression `json:"Group"`
	Hub   *getForPlayHub              `json:"Hub"`
}

// getForPlayGroupProgression is the escalation state of a mission: CurrentTier
// is the next tier to play (one past the highest completed tier) and MaxTier
// the number of tiers in the group.
type getForPlayGroupProgression struct {
	CurrentTier int `json:"CurrentTier"`
	MaxTier     int `json:"MaxTier"`
}

type getForPlayHub struct {
	Previous intelAndRank `json:"Previous"`
	Current  intelAndRank `json:"Current"`
}

type getForPlayResponse struct {
	Static  getForPlayStatic  `json:"Static"`
	Dynamic getForPlayDynamic `json:"Dynamic"`
}

type completeActiveChallengeRequest struct {
	ProfileId   string `json:"profileId"`
	ChallengeId string `json:"challengeId"`
}

type completeActiveChallengeResponse struct {
	CompletedChallengeIds  []string                `json:"CompletedChallengeIds"`
	UpdatedChallengeStates []updatedChallengeState `json:"UpdatedChallengeStates"`
}

type updatedChallengeState struct {
	Id              string `json:"Id"`
	CompletionState string `json:"CompletionState"`
	ProgressCurrent string `json:"ProgressCurrent"`
	ProgressMax     string `json:"ProgressMax"`
}

func (c *Handler) handleGetForPlay(w http.ResponseWriter, r *http.Request) {
	body, ok := shared.ParseBody[getForPlayRequest](r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	mission, contractFound := c.Content.Mission(body.MissionId)
	if !contractFound {
		c.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "could not find mission" + body.MissionId})
		return
	}

	userId, ok := shared.GetUserId(r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	user, err := c.Persistence.GetUser(ctx, userId)
	if err != nil {
		c.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	session, err := c.Persistence.CreateSession(ctx, *user, body.MissionId)

	if err != nil {
		c.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	ir := intelAndRank{Intel: user.IntelCurrency, Rank: user.Rank}
	progression := &getForPlayProgression{
		Hub: &getForPlayHub{
			Current:  ir,
			Previous: ir,
		},
	}

	var sessionResult any
	if body.MissionId == "" || mission.Gameplay.Type == 3 {
		// The hub: hand back the result of the session that just ended, if any,
		// so the client can show its summary.
		if last, ok := c.takeSessionResult(userId); ok {
			sessionResult = last
			progression.Hub = &getForPlayHub{
				Previous: intelAndRank{Intel: last.SessionProgression.Old.Intel, Rank: last.SessionProgression.Old.Level},
				Current:  intelAndRank{Intel: last.SessionProgression.New.Intel, Rank: last.SessionProgression.New.Level},
			}
		}
	} else {
		progression.Group = c.groupProgression(ctx, userId, mission)
	}

	c.WriteJSON(w, http.StatusOK, getForPlayResponse{
		Static: getForPlayStatic{
			Mission: mission,
		},
		Dynamic: getForPlayDynamic{
			NewSessionId:  session.SessionId,
			SessionResult: sessionResult,
			Progression:   progression,
		},
	})
}

// groupProgression returns the escalation state for a mission that belongs to
// an escalation group, or nil when it is not part of one.
func (c *Handler) groupProgression(ctx context.Context, userId string, mission content.Mission) *getForPlayGroupProgression {
	if mission.Group == nil {
		return nil
	}

	children := mission.Group.Children
	if len(children) == 0 && mission.Group.Parent != nil && *mission.Group.Parent != "" {
		if parent, ok := c.Content.Mission(*mission.Group.Parent); ok && parent.Group != nil {
			children = parent.Group.Children
		}
	}
	n := len(children)
	if n == 0 {
		return nil
	}

	completed := make(map[string]bool)
	if rows, err := c.Persistence.GetMissionProgressions(ctx, userId); err == nil {
		for _, row := range rows {
			if row.Completed {
				completed[row.MissionId] = true
			}
		}
	}

	tier := 1
	for i, child := range children {
		if completed[child] && i+1 < n {
			tier = i + 2
		}
	}

	return &getForPlayGroupProgression{CurrentTier: tier, MaxTier: n}
}

// rememberSessionResult keeps the last StopSession result for the user until
// the next hub GetForPlay collects it.
func (c *Handler) rememberSessionResult(userId string, result stopSessionResponse) {
	c.lastResultsMu.Lock()
	defer c.lastResultsMu.Unlock()
	if c.lastResults == nil {
		c.lastResults = make(map[string]stopSessionResponse)
	}
	c.lastResults[userId] = result
}

// takeSessionResult returns and clears the user's pending StopSession result.
func (c *Handler) takeSessionResult(userId string) (stopSessionResponse, bool) {
	c.lastResultsMu.Lock()
	defer c.lastResultsMu.Unlock()
	result, ok := c.lastResults[userId]
	if ok {
		delete(c.lastResults, userId)
	}
	return result, ok
}

// TODO: Cleanup
func (c *Handler) handleStopSession(w http.ResponseWriter, r *http.Request) {
	body, ok := shared.ParseBody[stopSessionRequest](r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// TODO: If sessionId is 00000000-0000-0000-0000-000000000000, don't grants unlocks?

	userId, ok := shared.GetUserId(r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	session, err := c.Persistence.GetCurrentSessionByUser(ctx, userId)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	mission, found := c.Content.Mission(session.ContractId)
	if !found {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	user, err := c.Persistence.GetUser(ctx, userId)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// A mission counts as completed once the client reports a score; campaign
	// missions (Type 2) complete on any stop. Quitting a TacSim mission early
	// leaves it open and pays nothing.
	completed := body.Score > 0 || mission.Gameplay.Type == 2

	rewards := stopSessionRewards{
		Xp:          mission.Gameplay.Rewards.Xp,
		Intel:       mission.Gameplay.Rewards.Intel,
		Unlockables: mission.Gameplay.Rewards.Unlockables,
	}
	if !completed {
		rewards.Xp = 0
		rewards.Intel = 0
		rewards.Unlockables = []string{}
	}

	for _, unlockable := range rewards.Unlockables {
		c.Persistence.CreateUnlockable(ctx, userId, unlockable)
	}

	oldProgression := stopSessionProgressionItem{
		int64(session.XpWas),
		session.RankWas,
		session.IntelCurrencyWas,
	}

	user.XPEarned += rewards.Xp
	user.IntelCurrency += rewards.Intel
	user.Rank = c.Content.LevelForXP(user.XPEarned)

	c.Persistence.UpdateUser(ctx, user)

	if _, err := seed.GrantEligibleSlots(ctx, c.Persistence, c.Content, userId); err != nil {
		c.Log.Error("failed to grant eligible gadget slots",
			slog.String("profile", userId), slog.String("error", err.Error()))
	}

	newProgression := stopSessionProgressionItem{
		user.XPEarned,
		user.Rank,
		user.IntelCurrency,
	}

	// MissionType is the mission's Gameplay.Type, except for the hub (Type 3),
	// which reports null. MissionTier is the escalation tier (1-based) or 1.
	missionType := any(nil)
	if mission.Gameplay.Type != 3 {
		missionType = mission.Gameplay.Type
	}
	missionTier := 1
	if _, _, index, isTier := c.Content.EscalationContext(session.ContractId); isTier {
		missionTier = index + 1
	}

	progressions := []content.MissionProgression{}
	if completed {
		changed, err := c.completeMission(ctx, userId, session.ContractId)
		if err != nil {
			c.Log.Error("failed to record mission completion",
				slog.String("profile", userId), slog.String("mission", session.ContractId), slog.String("error", err.Error()))
		} else {
			progressions = changed
		}
	}

	stopReason := 1
	if completed {
		stopReason = 0
	}

	// TODO: Get previous score from leaderboards
	response := stopSessionResponse{
		SessionId:              session.SessionId,
		Rewards:                rewards,
		AnyChallengesCompleted: false,
		MissionId:              session.ContractId,
		TotalRewards:           rewards,
		CompletionTime:         body.GameTime,
		GameTime:               body.GameTime,
		SessionProgression: stopSessionProgression{
			Old: oldProgression,
			New: newProgression,
		},
		StopReason:          stopReason,
		MissionType:         missionType,
		MissionTier:         missionTier,
		MissionProgressions: progressions,
		Score:               body.Score,
		ScoreDetails:        &body.ScoreDetails,
		ScoreDetailsDiff:    nil,
		PreviousScore:       0,
	}

	c.rememberSessionResult(userId, response)
	c.WriteJSON(w, http.StatusOK, response)
}

func (c *Handler) handleCompleteActiveChallenge(w http.ResponseWriter, r *http.Request) {
	body, ok := shared.ParseBody[completeActiveChallengeRequest](r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	userId, ok := shared.GetUserId(r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	_, created, err := c.Persistence.CreateChallenge(ctx, userId, body.ChallengeId)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// Already completed (e.g. the game retried the request): acknowledge without re-granting rewards.
	if !created {
		c.WriteJSON(w, http.StatusOK, completeActiveChallengeResponse{
			CompletedChallengeIds:  []string{},
			UpdatedChallengeStates: []updatedChallengeState{},
		})
		return
	}

	challenge, ok := c.Content.Challenge(body.ChallengeId)
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	for _, unlockable := range challenge.KntDefinition.Rewards.Unlockables {
		c.Persistence.CreateUnlockable(ctx, userId, unlockable)
	}

	user, err := c.Persistence.GetUser(ctx, userId)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	user.XPEarned += challenge.KntDefinition.Rewards.Xp
	user.IntelCurrency += challenge.KntDefinition.Rewards.Intel
	user.Rank = c.Content.LevelForXP(user.XPEarned)

	c.Persistence.UpdateUser(ctx, user)

	if _, err := seed.GrantEligibleSlots(ctx, c.Persistence, c.Content, userId); err != nil {
		c.Log.Error("failed to grant eligible gadget slots",
			slog.String("profile", userId), slog.String("error", err.Error()))
	}

	// TODO: Server-side has information about related challenges not in JSON, eg. completionist, infiltration and global challenges.
	c.WriteJSON(w, http.StatusOK, completeActiveChallengeResponse{
		CompletedChallengeIds:  []string{},
		UpdatedChallengeStates: []updatedChallengeState{},
	})
}
