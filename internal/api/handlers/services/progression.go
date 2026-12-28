package services

import (
	"context"
	"time"

	"github.com/thepeacockproject/Octopussy/internal/content"
	"github.com/thepeacockproject/Octopussy/internal/persistence"
)

// dotNetTimeLayout is the .NET round-trip UTC timestamp format the client
// parses for MissionProgression.Common.CompletionTime.
const dotNetTimeLayout = "2006-01-02T15:04:05.0000000Z"

// missionProgressionJSON renders a stored progression row as the client sees
// it in StopSession: the row's own fields, without the escalation-group
// derivation the menu applies (see missionProgressions).
func missionProgressionJSON(row persistence.UserMissionProgression) content.MissionProgression {
	mp := content.MissionProgression{
		Id:        row.ProgressionId,
		ProfileId: row.UserId,
		MissionId: row.MissionId,
	}
	if row.Completed {
		mp.Common = &content.MissionProgressionCommon{
			Completed:      true,
			CompletionTime: row.CompletionTime,
		}
	}
	if row.NextMissionId != "" {
		mp.Group = &content.MissionProgressionGroup{NextMissionId: row.NextMissionId}
	}
	return mp
}

// missionCompleted reports whether the player has completed missionId.
func (c *Handler) missionCompleted(ctx context.Context, userId, missionId string) bool {
	row, err := c.Persistence.GetMissionProgression(ctx, userId, missionId)
	return err == nil && row.Completed
}

// missionProgressions builds the menu's MissionProgressions list for a player.
// Escalation group rows are derived from their tiers: the group counts as
// completed once every tier is, and its NextMissionId is the first open tier
// (or the last tier once all are done).
func (c *Handler) missionProgressions(ctx context.Context, userId string) ([]content.MissionProgression, error) {
	rows, err := c.Persistence.GetMissionProgressions(ctx, userId)
	if err != nil {
		return nil, err
	}

	completed := make(map[string]bool, len(rows))
	for _, row := range rows {
		if row.Completed {
			completed[row.MissionId] = true
		}
	}

	list := make([]content.MissionProgression, 0, len(rows))
	for _, row := range rows {
		mp := missionProgressionJSON(row)

		isCompleted := row.Completed
		next := row.NextMissionId

		if m, ok := c.Content.Mission(row.MissionId); ok && m.Group != nil && len(m.Group.Children) > 0 {
			all := true
			next = ""
			for _, child := range m.Group.Children {
				if !completed[child] {
					if next == "" {
						next = child
					}
					all = false
				}
			}
			if all {
				next = m.Group.Children[len(m.Group.Children)-1]
			}
			isCompleted = all
		}

		mp.Common = nil
		if isCompleted {
			mp.Common = &content.MissionProgressionCommon{Completed: true, CompletionTime: row.CompletionTime}
		}
		mp.Group = nil
		if next != "" {
			mp.Group = &content.MissionProgressionGroup{NextMissionId: next}
		}
		list = append(list, mp)
	}

	return list, nil
}

// completeMission records missionId as completed for the player and returns
// the progression rows that changed. Completing an escalation tier also marks
// the earlier tiers completed and updates the group row with the next open
// tier; a mission in a multi-entry mission list unlocks the next list entry.
func (c *Handler) completeMission(ctx context.Context, userId, missionId string) ([]content.MissionProgression, error) {
	now := time.Now().UTC().Format(dotNetTimeLayout)

	var changed []string
	addChanged := func(id string) {
		for _, existing := range changed {
			if existing == id {
				return
			}
		}
		changed = append(changed, id)
	}

	mark := func(id, next string) error {
		row, err := c.Persistence.EnsureMissionProgression(ctx, userId, id)
		if err != nil {
			return err
		}
		row.Completed = true
		row.CompletionTime = now
		row.NextMissionId = next
		return c.Persistence.UpdateMissionProgression(ctx, row)
	}

	if err := mark(missionId, ""); err != nil {
		return nil, err
	}
	addChanged(missionId)

	if group, children, index, ok := c.Content.EscalationContext(missionId); ok {
		for i := 0; i < index; i++ {
			if c.missionCompleted(ctx, userId, children[i]) {
				continue
			}
			if err := mark(children[i], ""); err != nil {
				return nil, err
			}
			addChanged(children[i])
		}

		next := ""
		all := true
		for _, child := range children {
			if !c.missionCompleted(ctx, userId, child) {
				if next == "" {
					next = child
				}
				all = false
			}
		}
		if all {
			next = children[len(children)-1]
		}

		groupRow, err := c.Persistence.EnsureMissionProgression(ctx, userId, group)
		if err != nil {
			return nil, err
		}
		groupRow.NextMissionId = next
		if all {
			groupRow.Completed = true
			groupRow.CompletionTime = now
		} else {
			groupRow.Completed = false
			groupRow.CompletionTime = ""
		}
		if err := c.Persistence.UpdateMissionProgression(ctx, groupRow); err != nil {
			return nil, err
		}
		addChanged(group)
	}

	if next, ok := c.Content.MissionListNext(missionId); ok {
		if err := mark(missionId, next); err != nil {
			return nil, err
		}
	}

	result := make([]content.MissionProgression, 0, len(changed))
	for _, id := range changed {
		row, err := c.Persistence.GetMissionProgression(ctx, userId, id)
		if err != nil {
			return nil, err
		}
		result = append(result, missionProgressionJSON(*row))
	}

	return result, nil
}
