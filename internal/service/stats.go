package service

import (
	"context"

	"github.com/hackfeed/taskmaster/internal/domain"
)

type Stats struct {
	stats StatsRepository
	teams TeamRepository
}

func NewStats(stats StatsRepository, teams TeamRepository) *Stats {
	return &Stats{stats: stats, teams: teams}
}

func (s *Stats) Team(ctx context.Context, userID, teamID int64) (*domain.TeamStats, error) {
	member, err := membership(ctx, s.teams, teamID, userID)
	if err != nil {
		return nil, err
	}
	if !CanViewStats(member.Role) {
		return nil, domain.ErrForbidden
	}
	return s.stats.TeamStats(ctx, teamID)
}
