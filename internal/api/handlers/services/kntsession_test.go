package services_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/thepeacockproject/Octopussy/internal/api/apitest"
	"github.com/thepeacockproject/Octopussy/internal/content"
)

const (
	escalationGroupID = "group-1"
	escalationTier1   = "tier-1"
	escalationTier2   = "tier-2"
	escalationTier3   = "tier-3"
	hubMissionID      = "hub"
	listMission1      = "mission-1"
	listMission2      = "mission-2"
)

// progressionContent is a small catalog with a three-tier escalation group,
// a two-entry mission list and the hub.
func progressionContent(t *testing.T) fstest.MapFS {
	t.Helper()

	tier := func(id, parent string) string {
		return `{"id":"` + id + `","Gameplay":{"Checkpoint":"` + id + `","Tags":["escalation"],"Type":1,` +
			`"Rewards":{"Xp":0,"Intel":100,"Unlockables":[]},"RequirementTags":"","RequiredCheckpoint":"","Entitlements":[]},` +
			`"Ui":{"Title":"` + id + `"},"Ugc":{"Objectives":[]},` +
			`"Group":{"Parent":"` + parent + `","Children":null}}`
	}

	missions := map[string]string{
		"missions/" + escalationGroupID + ".json": `{"id":"` + escalationGroupID + `","Gameplay":{"Checkpoint":"group","Tags":["escalation"],"Type":1,` +
			`"Rewards":{"Xp":0,"Intel":0,"Unlockables":[]},"RequirementTags":"","RequiredCheckpoint":"","Entitlements":[]},` +
			`"Ui":{"Title":"group"},"Ugc":{"Objectives":[]},` +
			`"Group":{"Parent":null,"Children":["` + escalationTier1 + `","` + escalationTier2 + `","` + escalationTier3 + `"]}}`,
		"missions/" + escalationTier1 + ".json": tier(escalationTier1, escalationGroupID),
		"missions/" + escalationTier2 + ".json": tier(escalationTier2, escalationGroupID),
		"missions/" + escalationTier3 + ".json": tier(escalationTier3, escalationGroupID),
		"missions/" + listMission1 + ".json": `{"id":"` + listMission1 + `","Gameplay":{"Checkpoint":"m1","Tags":["mission"],"Type":0,` +
			`"Rewards":{"Xp":10,"Intel":20,"Unlockables":[]},"RequirementTags":"","RequiredCheckpoint":"","Entitlements":[]},` +
			`"Ui":{"Title":"m1"},"Ugc":{"Objectives":[]},"Group":null}`,
		"missions/" + listMission2 + ".json": `{"id":"` + listMission2 + `","Gameplay":{"Checkpoint":"m2","Tags":["mission"],"Type":0,` +
			`"Rewards":{"Xp":10,"Intel":20,"Unlockables":[]},"RequirementTags":"","RequiredCheckpoint":"","Entitlements":[]},` +
			`"Ui":{"Title":"m2"},"Ugc":{"Objectives":[]},"Group":null}`,
		"missions/" + hubMissionID + ".json": `{"id":"` + hubMissionID + `","Gameplay":{"Checkpoint":"OnlineHub","Tags":["online_hub"],"Type":3,` +
			`"Rewards":{"Xp":0,"Intel":0,"Unlockables":[]},"RequirementTags":"","RequiredCheckpoint":"","Entitlements":[]},` +
			`"Ui":{"Title":"Hub"},"Ugc":{"Objectives":[]},"Group":null}`,
	}

	fsys := fstest.MapFS{
		"menu/mission_lists.json": {Data: []byte(`[` +
			`{"Name":"KNT_Missions","Missions":["` + listMission1 + `","` + listMission2 + `"]},` +
			`{"Name":"KNT_Escalations","Missions":["` + escalationGroupID + `"]}]`)},
		"menu/player_levels.json":  {Data: []byte(`{"XpThresholds":[3950,7900]}`)},
		"privacypolicy_pc_en.json": {Data: []byte(`{}`)},
		"challenges.json":          {Data: []byte(`[]`)},
		"unlockables.json":         {Data: []byte(`[]`)},
	}
	for name, data := range missions {
		fsys[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return fsys
}

type sessionProgressionItem struct {
	Xp    int64
	Level int
	Intel int
}

type stopSessionResponse struct {
	SessionId           string
	Rewards             struct{ Xp int64; Intel int }
	MissionId           string
	MissionType         *int
	MissionTier         int
	MissionProgressions []content.MissionProgression
	CompletionTime      float64
	GameTime            float64
	StopReason          int
	Score               int
	SessionProgression  struct {
		Old sessionProgressionItem
		New sessionProgressionItem
	}
}

type getForPlayResponse struct {
	Static struct{ Mission content.Mission }
	Dynamic struct {
		NewSessionId  string
		SessionResult json.RawMessage
		Progression   struct {
			Group *struct{ CurrentTier, MaxTier int }
			Hub   *struct{ Previous, Current struct{ Intel, Rank int } }
		}
	}
}

func postJSON(t *testing.T, h http.Handler, token, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func getForPlay(t *testing.T, h http.Handler, token, missionId string) getForPlayResponse {
	t.Helper()
	rr := postJSON(t, h, token, "/services/KntSessionService/GetForPlay", `{"missionId":"`+missionId+`","isResume":false}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("GetForPlay(%s) status = %d, want 200 (body %s)", missionId, rr.Code, rr.Body.String())
	}
	var resp getForPlayResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode GetForPlay: %v", err)
	}
	return resp
}

func stopSession(t *testing.T, h http.Handler, token string, score int) stopSessionResponse {
	t.Helper()
	body := `{"gameTime":42.5,"score":` + itoa(score) + `,"sessionId":"00000000-0000-0000-0000-000000000000",` +
		`"scoreDetails":{"Time":1,"Precision":2,"Flair":3},"sessionDetails":{"CheckpointTimes":[],"ExtraIntel":0}}`
	rr := postJSON(t, h, token, "/services/KntSessionService/StopSession", body)
	if rr.Code != http.StatusOK {
		t.Fatalf("StopSession status = %d, want 200 (body %s)", rr.Code, rr.Body.String())
	}
	var resp stopSessionResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode StopSession: %v", err)
	}
	return resp
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func menuProgressions(t *testing.T, h http.Handler, token string) []content.MissionProgression {
	t.Helper()
	rr := postJSON(t, h, token, "/services/KntAggregateService/GetMenuContentV2", `{}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("GetMenuContentV2 status = %d, want 200 (body %s)", rr.Code, rr.Body.String())
	}
	var resp struct {
		MissionProgressions []content.MissionProgression
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode menu: %v", err)
	}
	return resp.MissionProgressions
}

func findProgression(list []content.MissionProgression, missionId string) *content.MissionProgression {
	for i := range list {
		if list[i].MissionId == missionId {
			return &list[i]
		}
	}
	return nil
}

func TestEscalationProgressUnlocksNextTier(t *testing.T) {
	c, _ := apitest.NewTestControllerWithContent(t, progressionContent(t))
	h := c.Handler()
	token := steamLogin(t, h, "123")

	start := getForPlay(t, h, token, escalationTier1)
	if start.Dynamic.Progression.Group == nil {
		t.Fatal("GetForPlay tier 1: Progression.Group is null, want {1, 3}")
	}
	if g := *start.Dynamic.Progression.Group; g.CurrentTier != 1 || g.MaxTier != 3 {
		t.Errorf("GetForPlay tier 1: Group = %+v, want {CurrentTier:1 MaxTier:3}", g)
	}

	stop := stopSession(t, h, token, 5000)
	if stop.MissionType == nil || *stop.MissionType != 1 {
		t.Errorf("MissionType = %v, want 1", stop.MissionType)
	}
	if stop.MissionTier != 1 {
		t.Errorf("MissionTier = %d, want 1", stop.MissionTier)
	}
	if stop.StopReason != 0 {
		t.Errorf("StopReason = %d, want 0", stop.StopReason)
	}
	if stop.GameTime != 42.5 || stop.CompletionTime != 42.5 {
		t.Errorf("GameTime = %v, CompletionTime = %v, want 42.5", stop.GameTime, stop.CompletionTime)
	}
	if len(stop.MissionProgressions) != 2 {
		t.Fatalf("MissionProgressions = %+v, want tier and group entries", stop.MissionProgressions)
	}

	tier := findProgression(stop.MissionProgressions, escalationTier1)
	if tier == nil || tier.Common == nil || !tier.Common.Completed || tier.Group != nil {
		t.Errorf("tier progression = %+v, want completed with no next mission", tier)
	}
	if tier != nil && tier.Common != nil {
		if _, err := time.Parse("2006-01-02T15:04:05.0000000Z", tier.Common.CompletionTime); err != nil {
			t.Errorf("CompletionTime %q is not a .NET timestamp: %v", tier.Common.CompletionTime, err)
		}
	}
	group := findProgression(stop.MissionProgressions, escalationGroupID)
	if group == nil || group.Common != nil || group.Group == nil || group.Group.NextMissionId != escalationTier2 {
		t.Errorf("group progression = %+v, want open with NextMissionId %s", group, escalationTier2)
	}

	next := getForPlay(t, h, token, escalationTier2)
	if next.Dynamic.Progression.Group == nil || next.Dynamic.Progression.Group.CurrentTier != 2 || next.Dynamic.Progression.Group.MaxTier != 3 {
		t.Errorf("GetForPlay tier 2: Group = %+v, want {CurrentTier:2 MaxTier:3}", next.Dynamic.Progression.Group)
	}

	menu := menuProgressions(t, h, token)
	if got := findProgression(menu, escalationTier1); got == nil || got.Common == nil || !got.Common.Completed {
		t.Errorf("menu tier progression = %+v, want completed", got)
	}
	if got := findProgression(menu, escalationGroupID); got == nil || got.Common != nil || got.Group == nil || got.Group.NextMissionId != escalationTier2 {
		t.Errorf("menu group progression = %+v, want open with NextMissionId %s", got, escalationTier2)
	}

	stop = stopSession(t, h, token, 1000)
	if got := findProgression(stop.MissionProgressions, escalationGroupID); got == nil || got.Group == nil || got.Group.NextMissionId != escalationTier3 {
		t.Errorf("after tier 2: group progression = %+v, want NextMissionId %s", got, escalationTier3)
	}

	getForPlay(t, h, token, escalationTier3)
	stop = stopSession(t, h, token, 1000)
	group = findProgression(stop.MissionProgressions, escalationGroupID)
	if group == nil || group.Common == nil || !group.Common.Completed || group.Group == nil || group.Group.NextMissionId != escalationTier3 {
		t.Errorf("after tier 3: group progression = %+v, want completed with NextMissionId %s", group, escalationTier3)
	}

	menu = menuProgressions(t, h, token)
	if got := findProgression(menu, escalationGroupID); got == nil || got.Common == nil || !got.Common.Completed || got.Group == nil || got.Group.NextMissionId != escalationTier3 {
		t.Errorf("menu after tier 3: group progression = %+v, want completed with NextMissionId %s", got, escalationTier3)
	}

	replay := getForPlay(t, h, token, escalationTier1)
	if replay.Dynamic.Progression.Group == nil || replay.Dynamic.Progression.Group.CurrentTier != 3 || replay.Dynamic.Progression.Group.MaxTier != 3 {
		t.Errorf("GetForPlay after full clear: Group = %+v, want {CurrentTier:3 MaxTier:3}", replay.Dynamic.Progression.Group)
	}
}

func TestStopSessionEarlyQuitLeavesMissionOpen(t *testing.T) {
	c, _ := apitest.NewTestControllerWithContent(t, progressionContent(t))
	h := c.Handler()
	token := steamLogin(t, h, "123")

	getForPlay(t, h, token, escalationTier1)
	stop := stopSession(t, h, token, 0)
	if stop.StopReason != 1 {
		t.Errorf("StopReason = %d, want 1 for an unfinished session", stop.StopReason)
	}
	if len(stop.MissionProgressions) != 0 {
		t.Errorf("MissionProgressions = %+v, want none", stop.MissionProgressions)
	}
	if stop.Rewards.Xp != 0 || stop.Rewards.Intel != 0 {
		t.Errorf("Rewards = %+v, want 0/0", stop.Rewards)
	}
	if stop.MissionType == nil || *stop.MissionType != 1 || stop.MissionTier != 1 {
		t.Errorf("MissionType/MissionTier = %v/%d, want 1/1", stop.MissionType, stop.MissionTier)
	}

	again := getForPlay(t, h, token, escalationTier1)
	if again.Dynamic.Progression.Group == nil || again.Dynamic.Progression.Group.CurrentTier != 1 {
		t.Errorf("Group after quit = %+v, want CurrentTier 1", again.Dynamic.Progression.Group)
	}
	if menu := menuProgressions(t, h, token); len(menu) != 0 {
		t.Errorf("menu progressions = %+v, want none", menu)
	}
}

func TestStopSessionHubHasNullMissionType(t *testing.T) {
	c, _ := apitest.NewTestControllerWithContent(t, progressionContent(t))
	h := c.Handler()
	token := steamLogin(t, h, "123")

	getForPlay(t, h, token, hubMissionID)
	stop := stopSession(t, h, token, 0)
	if stop.MissionType != nil {
		t.Errorf("MissionType = %v, want null for the hub", *stop.MissionType)
	}
	if stop.MissionTier != 1 {
		t.Errorf("MissionTier = %d, want 1", stop.MissionTier)
	}
	if len(stop.MissionProgressions) != 0 {
		t.Errorf("MissionProgressions = %+v, want none", stop.MissionProgressions)
	}
}

func TestMissionListUnlocksNextEntry(t *testing.T) {
	c, _ := apitest.NewTestControllerWithContent(t, progressionContent(t))
	h := c.Handler()
	token := steamLogin(t, h, "123")

	start := getForPlay(t, h, token, listMission1)
	if start.Dynamic.Progression.Group != nil {
		t.Errorf("GetForPlay mission-1: Group = %+v, want null", start.Dynamic.Progression.Group)
	}

	stop := stopSession(t, h, token, 100)
	if stop.MissionType == nil || *stop.MissionType != 0 {
		t.Errorf("MissionType = %v, want 0", stop.MissionType)
	}
	if stop.Rewards.Xp != 10 || stop.Rewards.Intel != 20 {
		t.Errorf("Rewards = %+v, want 10 xp / 20 intel", stop.Rewards)
	}
	got := findProgression(stop.MissionProgressions, listMission1)
	if got == nil || got.Common == nil || !got.Common.Completed || got.Group == nil || got.Group.NextMissionId != listMission2 {
		t.Errorf("progression = %+v, want completed with NextMissionId %s", got, listMission2)
	}

	menu := menuProgressions(t, h, token)
	if got := findProgression(menu, listMission1); got == nil || got.Group == nil || got.Group.NextMissionId != listMission2 {
		t.Errorf("menu progression = %+v, want NextMissionId %s", got, listMission2)
	}
}

func TestHubGetForPlayReturnsLastSessionResult(t *testing.T) {
	c, _ := apitest.NewTestControllerWithContent(t, progressionContent(t))
	h := c.Handler()
	token := steamLogin(t, h, "123")

	getForPlay(t, h, token, escalationTier1)
	stop := stopSession(t, h, token, 5000)

	hub := getForPlay(t, h, token, hubMissionID)
	if len(hub.Dynamic.SessionResult) == 0 || string(hub.Dynamic.SessionResult) == "null" {
		t.Fatal("hub GetForPlay: SessionResult is null, want the last StopSession result")
	}
	var result stopSessionResponse
	if err := json.Unmarshal(hub.Dynamic.SessionResult, &result); err != nil {
		t.Fatalf("decode SessionResult: %v", err)
	}
	if result.MissionId != escalationTier1 || result.Score != 5000 {
		t.Errorf("SessionResult = mission %s score %d, want %s 5000", result.MissionId, result.Score, escalationTier1)
	}
	if hub.Dynamic.Progression.Hub == nil ||
		hub.Dynamic.Progression.Hub.Previous.Intel != stop.SessionProgression.Old.Intel ||
		hub.Dynamic.Progression.Hub.Current.Intel != stop.SessionProgression.New.Intel {
		t.Errorf("hub progression = %+v, want Previous/Current from the session result", hub.Dynamic.Progression.Hub)
	}

	second := getForPlay(t, h, token, hubMissionID)
	if string(second.Dynamic.SessionResult) != "null" {
		t.Errorf("second hub GetForPlay: SessionResult = %s, want null", second.Dynamic.SessionResult)
	}
}
