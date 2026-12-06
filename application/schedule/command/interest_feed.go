package command

import (
	"context"
	"fmt"

	"telebrain/domain/schedule"
	settingsdomain "telebrain/domain/settings"
)

// SeedInterestFeed creates the default interest feed schedule a single time.
type SeedInterestFeed struct {
	flag   schedule.SeedFlag
	create *CreateSchedule
}

// NewSeedInterestFeed creates the command; create stores the schedule.
func NewSeedInterestFeed(flag schedule.SeedFlag, create *CreateSchedule) *SeedInterestFeed {
	return &SeedInterestFeed{flag: flag, create: create}
}

// Handle creates the schedule for the home chat of config when it was never created and the home chat is set, then
// records that it was; a failure leaves the record unset so the next call tries again. The owner pausing or deleting
// the schedule changes nothing here.
func (command *SeedInterestFeed) Handle(ctx context.Context, config settingsdomain.Config) error {
	if config.Chat.GroupID == 0 {
		return nil
	}
	seeded, err := command.flag.Seeded(ctx)
	if err != nil {
		return fmt.Errorf("read the interest feed flag: %w", err)
	}
	if seeded {
		return nil
	}
	input := schedule.InterestFeedInput(config.Chat.GroupID, config.Chat.HomeThreadID, config.Brain.Agent)
	if _, err := command.create.Handle(ctx, input); err != nil {
		return fmt.Errorf("create the interest feed schedule: %w", err)
	}
	if err := command.flag.MarkSeeded(ctx); err != nil {
		return fmt.Errorf("record the interest feed schedule: %w", err)
	}
	return nil
}
