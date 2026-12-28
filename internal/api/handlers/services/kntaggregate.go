package services

import (
	"log/slog"
	"net/http"

	"github.com/thepeacockproject/Octopussy/internal/api/shared"
	"github.com/thepeacockproject/Octopussy/internal/content"
)

// handleGetMenuContent answers KntAggregateService/GetMenuContent with the
// aggregated mission catalog (mission lists, the mission pool, progressions,
// and player levels). The data is static and assembled by the content store.
//
// TODO: MissionProgressions is currently null for everyone; once we track
// per-profile progression it should be populated from the caller's profile.
func (c *Handler) handleGetMenuContent(w http.ResponseWriter, _ *http.Request) {
	c.WriteJSON(w, http.StatusOK, c.Content.MenuContent())
}

// missionV2 mirrors game 1.4's SKntPlayerMission: the 1.3 mission nested under
// "Mission", next to the package and entitlement lists. Flattening the mission
// fields makes the client parse every mission as empty.
type missionV2 struct {
	Mission                content.Mission `json:"Mission"`
	EnginePackageNames     []string        `json:"EnginePackageNames"`
	IoiAccountEntitlements []string        `json:"IoiAccountEntitlements"`
	PlatformEntitlements   []string        `json:"PlatformEntitlements"`
}

type menuContentV2 struct {
	MissionLists        []content.MissionList        `json:"MissionLists"`
	Missions            []missionV2                  `json:"Missions"`
	MissionProgressions []content.MissionProgression `json:"MissionProgressions"`
	PlayerLevels        content.PlayerLevels         `json:"PlayerLevels"`
}

// handleGetMenuContentV2 answers game 1.4's GetMenuContentV2 with the same
// catalog, each mission carrying the per-player package/entitlement lists
// (empty: nothing beyond the base game is required) and the player's mission
// progressions (completed missions and the next tier/entry they unlock).
func (c *Handler) handleGetMenuContentV2(w http.ResponseWriter, r *http.Request) {
	doc := c.Content.MenuContent()

	missions := make([]missionV2, 0, len(doc.Missions))
	for _, m := range doc.Missions {
		missions = append(missions, missionV2{
			Mission:                m,
			EnginePackageNames:     []string{},
			IoiAccountEntitlements: []string{},
			PlatformEntitlements:   []string{},
		})
	}

	progressions := doc.MissionProgressions
	if userId, ok := shared.GetUserId(r); ok {
		if loaded, err := c.missionProgressions(r.Context(), userId); err == nil {
			progressions = loaded
		} else {
			c.Log.Error("failed to load mission progressions",
				slog.String("profile", userId), slog.String("error", err.Error()))
		}
	}

	c.WriteJSON(w, http.StatusOK, menuContentV2{
		MissionLists:        doc.MissionLists,
		Missions:            missions,
		MissionProgressions: progressions,
		PlayerLevels:        doc.PlayerLevels,
	})
}
