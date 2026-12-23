package agenthome

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// MaxSkillBytes is the largest SKILL.md that can be saved.
const MaxSkillBytes = 64 << 10

// SkillRoot is one of the skill folders of a home.
type SkillRoot string

// The skill folders: .claude\skills and .agents\skills.
const (
	ClaudeSkills SkillRoot = "claude"
	AgentsSkills SkillRoot = "agents"
)

// SkillRef names one skill by its skill folder and its own folder in it.
type SkillRef struct {
	Root   SkillRoot
	Folder string
}

// Skill is one skill of a home; Path is its SKILL.md.
type Skill struct {
	Ref         SkillRef
	Name        string
	Description string
	Path        string
}

// SkillFile is a skill with the text after its frontmatter.
type SkillFile struct {
	Skill
	Body string
}

// SkillDraft is what a skill is saved with.
type SkillDraft struct {
	Name        string
	Description string
	Body        string
}

var (
	// ErrUnknownSkill is a reference to no skill of the home.
	ErrUnknownSkill = errors.New("unknown skill")
	// ErrSkillName is a name that cannot be a skill folder.
	ErrSkillName = errors.New("invalid skill name")
	// ErrSkillExists is a name another folder of the skill folder has.
	ErrSkillExists = errors.New("the skill name is in use")
	// ErrSkillTooLarge is a SKILL.md over MaxSkillBytes.
	ErrSkillTooLarge = errors.New("the skill file is too large")
	// ErrSkillOutside is a path that a link leads out of the skill folders of the home.
	ErrSkillOutside = errors.New("the skill is outside the home")
)

// MaxSkillNameChars is the longest skill name.
const MaxSkillNameChars = 64

var skillName = regexp.MustCompile(`^[a-z0-9-]{1,` + strconv.Itoa(MaxSkillNameChars) + `}$`)

// deviceNames cannot be folder names on Windows.
var deviceNames = []string{"con", "prn", "aux", "nul", "com0", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
	"lpt0", "lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9"}

// ValidateSkillName accepts 1 to 64 lowercase letters, digits and hyphens that can name a folder.
func ValidateSkillName(name string) error {
	if !skillName.MatchString(name) || slices.Contains(deviceNames, name) {
		return ErrSkillName
	}
	return nil
}

// Validate accepts a known skill folder and a folder that is one path element of it. Windows drops trailing dots and
// spaces of a name, so a folder must not end in them.
func (ref SkillRef) Validate() error {
	if (ref.Root != ClaudeSkills && ref.Root != AgentsSkills) || ref.Folder == "" || strings.ContainsAny(ref.Folder, `/\:`) ||
		strings.TrimRight(ref.Folder, ". ") != ref.Folder {
		return ErrUnknownSkill
	}
	return nil
}
