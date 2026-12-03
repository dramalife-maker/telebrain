// Package agenthome is the home folder of an agent: where it is and what it holds.
package agenthome

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
)

// MaxMemoryBytes is the largest memory file that can be saved.
const MaxMemoryBytes = 64 << 10

// defaultHomes holds the default homes, beside the database.
const defaultHomes = "agents"

var (
	// ErrUnknownAgent is an id no stored agent has.
	ErrUnknownAgent = errors.New("unknown agent")
	// ErrHomeMissing is a configured home that is not an existing folder.
	ErrHomeMissing = errors.New("the configured home is not a folder")
	// ErrMemoryTooLarge is memory text over MaxMemoryBytes.
	ErrMemoryTooLarge = errors.New("the memory text is too large")
	// ErrMemoryOutside is a .brain or MEMORY.md that a link leads out of the home.
	ErrMemoryOutside = errors.New("the memory file is outside the home")
)

// Homes resolves the homes of the agents of one database; DatabasePath must be absolute for absolute default homes.
type Homes struct {
	DatabasePath string
}

// Of is the home folder of the agent id: homeDir when set, otherwise agents\<id> beside the database.
func (homes Homes) Of(id int64, homeDir string) string {
	if homeDir != "" {
		return homeDir
	}
	return filepath.Join(filepath.Dir(homes.DatabasePath), defaultHomes, strconv.FormatInt(id, 10))
}

// IsFolder tells whether path is an existing folder.
func IsFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// Files is what a home holds: the memory file .brain\MEMORY.md and the skills. The memory methods keep to home and every
// skill method to the skill folders of home, links followed.
type Files interface {
	// ReadMemory is the content of the memory file, blank when there is none.
	ReadMemory(home string) (string, error)
	// WriteMemory replaces the memory file, creating the folders it needs including home.
	WriteMemory(home, content string) error
	// Skills are the skills of home in name order.
	Skills(home string) ([]Skill, error)
	// ReadSkill is the skill of ref.
	ReadSkill(home string, ref SkillRef) (SkillFile, error)
	// CreateSkill adds the skill of draft to the skill folder root, creating the folders it needs including home.
	CreateSkill(home string, root SkillRoot, draft SkillDraft) (Skill, error)
	// SaveSkill writes draft over the skill of ref, renaming its folder when the name changes. Other frontmatter keys
	// and other files of the folder stay.
	SaveSkill(home string, ref SkillRef, draft SkillDraft) (Skill, error)
	// DeleteSkill removes the folder of the skill.
	DeleteSkill(home string, ref SkillRef) error
	// IsMemoryUnignored is true only when git reports that home is in a working tree that does not ignore the memory file.
	IsMemoryUnignored(ctx context.Context, home string) bool
}
