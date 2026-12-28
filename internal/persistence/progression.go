package persistence

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm/clause"
)

// GetMissionProgressions returns a user's mission progression rows in the
// order they were first created.
func (s *Store) GetMissionProgressions(ctx context.Context, userId string) ([]UserMissionProgression, error) {
	var rows []UserMissionProgression

	err := s.db.
		WithContext(ctx).
		Where("user_id = ?", userId).
		Order("created_at ASC, mission_id ASC").
		Find(&rows).
		Error

	if err != nil {
		return rows, fmt.Errorf("failed to retrieve mission progressions for userId %s: %w", userId, err)
	}

	return rows, nil
}

// GetMissionProgression reads one progression row.
func (s *Store) GetMissionProgression(ctx context.Context, userId, missionId string) (*UserMissionProgression, error) {
	var row UserMissionProgression

	err := s.db.
		WithContext(ctx).
		Where("user_id = ? AND mission_id = ?", userId, missionId).
		First(&row).
		Error

	if err != nil {
		return nil, fmt.Errorf("failed to retrieve mission progression %s for userId %s: %w", missionId, userId, err)
	}

	return &row, nil
}

// EnsureMissionProgression returns the user's row for missionId, creating an
// uncompleted one with a fresh progression id when none exists.
func (s *Store) EnsureMissionProgression(ctx context.Context, userId, missionId string) (*UserMissionProgression, error) {
	if row, err := s.GetMissionProgression(ctx, userId, missionId); err == nil {
		return row, nil
	}

	row := UserMissionProgression{
		UserId:        userId,
		MissionId:     missionId,
		ProgressionId: uuid.New().String(),
	}

	res := s.db.
		WithContext(ctx).
		Omit("User").
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&row)

	if res.Error != nil {
		return nil, fmt.Errorf("failed to create mission progression %s for userId %s: %w", missionId, userId, res.Error)
	}

	if res.RowsAffected == 0 {
		return s.GetMissionProgression(ctx, userId, missionId)
	}

	return &row, nil
}

// UpdateMissionProgression writes a row's completion state.
func (s *Store) UpdateMissionProgression(ctx context.Context, row *UserMissionProgression) error {
	err := s.db.
		WithContext(ctx).
		Model(&UserMissionProgression{}).
		Where("user_id = ? AND mission_id = ?", row.UserId, row.MissionId).
		Updates(map[string]any{
			"completed":       row.Completed,
			"completion_time": row.CompletionTime,
			"next_mission_id": row.NextMissionId,
		}).
		Error

	if err != nil {
		return fmt.Errorf("failed to update mission progression %s for userId %s: %w", row.MissionId, row.UserId, err)
	}

	return nil
}
