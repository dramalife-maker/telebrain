package agenthome

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	domain "telebrain/domain/agenthome"
	"telebrain/domain/project"

	"gopkg.in/yaml.v2"
)

const (
	skillFileName  = "SKILL.md"
	byteOrderMark  = "\xef\xbb\xbf"
	frontmatterEnd = "\n---"
)

// skillRoots are where a home keeps its skills, one folder each.
var skillRoots = []domain.SkillRoot{domain.ClaudeSkills, domain.AgentsSkills}

func skillRootPath(home string, root domain.SkillRoot) string {
	return filepath.Join(home, "."+string(root), "skills")
}

// document is a SKILL.md split into its frontmatter keys, in their order, and the text after them.
type document struct {
	keys yaml.MapSlice
	body string
}

// parseDocument reads a SKILL.md; a frontmatter that cannot be read leaves no keys and the whole text as body.
func parseDocument(content []byte) document {
	text := strings.ReplaceAll(strings.TrimPrefix(string(content), byteOrderMark), "\r\n", "\n")
	whole := document{body: text}
	rest, isOpened := strings.CutPrefix(text, "---\n")
	header, tail, isClosed := strings.Cut(rest, frontmatterEnd)
	if !isOpened || !isClosed {
		return whole
	}
	var keys yaml.MapSlice
	if err := yaml.Unmarshal([]byte(header), &keys); err != nil {
		return whole
	}
	_, body, _ := strings.Cut(tail, "\n")
	return document{keys: keys, body: strings.TrimPrefix(body, "\n")}
}

func (parsed document) text(key string) string {
	for _, item := range parsed.keys {
		if item.Key == key && item.Value != nil {
			return strings.TrimSpace(fmt.Sprint(item.Value))
		}
	}
	return ""
}

func (parsed *document) set(key, value string) {
	for index, item := range parsed.keys {
		if item.Key == key {
			parsed.keys[index].Value = value
			return
		}
	}
	parsed.keys = append(parsed.keys, yaml.MapItem{Key: key, Value: value})
}

// render is the SKILL.md of draft over the keys of parsed.
func (parsed document) render(draft domain.SkillDraft) ([]byte, error) {
	parsed.set("name", draft.Name)
	parsed.set("description", strings.TrimSpace(draft.Description))
	header, err := yaml.Marshal(parsed.keys)
	if err != nil {
		return nil, fmt.Errorf("encode the frontmatter: %w", err)
	}
	body := strings.Trim(strings.ReplaceAll(draft.Body, "\r\n", "\n"), "\n")
	var content bytes.Buffer
	content.WriteString("---\n")
	content.Write(header)
	content.WriteString("---\n")
	if body != "" {
		content.WriteString("\n" + body + "\n")
	}
	if content.Len() > domain.MaxSkillBytes {
		return nil, domain.ErrSkillTooLarge
	}
	return content.Bytes(), nil
}

func describeSkill(home string, ref domain.SkillRef, parsed document) domain.Skill {
	name := parsed.text("name")
	if name == "" {
		name = ref.Folder
	}
	return domain.Skill{
		Ref: ref, Name: name, Description: parsed.text("description"),
		Path: filepath.Join(skillRootPath(home, ref.Root), ref.Folder, skillFileName),
	}
}

// Skills implements agenthome.Files: one skill for every folder of a skill folder that has a SKILL.md. A skill folder or
// SKILL.md that a link leads out of the home is neither read nor listed.
func (Files) Skills(home string) ([]domain.Skill, error) {
	skills := []domain.Skill{}
	for _, root := range skillRoots {
		parent := skillRootPath(home, root)
		if !isWithin(home, parent) {
			continue
		}
		entries, err := os.ReadDir(parent)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("list %s: %w", parent, err)
		}
		for _, entry := range entries {
			path := filepath.Join(parent, entry.Name(), skillFileName)
			if !isWithin(parent, path) {
				continue
			}
			content, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			skills = append(skills, describeSkill(home, domain.SkillRef{Root: root, Folder: entry.Name()}, parseDocument(content)))
		}
	}
	slices.SortStableFunc(skills, func(first, second domain.Skill) int { return strings.Compare(first.Name, second.Name) })
	return skills, nil
}

// isWithin tells whether path, with every link followed, is parent or inside it. Both must exist.
func isWithin(parent, path string) bool {
	realParent, parentOK := project.RealPath(parent)
	realPath, pathOK := project.RealPath(path)
	if !parentOK || !pathOK || realParent == "" || realPath == "" {
		return false
	}
	relative, err := filepath.Rel(realParent, realPath)
	return err == nil && filepath.IsLocal(relative)
}

// existing is path or the closest folder above it that exists.
func existing(path string) string {
	for {
		if _, err := os.Lstat(path); err == nil || filepath.Dir(path) == path {
			return path
		}
		path = filepath.Dir(path)
	}
}

// locate is the SKILL.md of ref and its content. The skill folder must stay in the home and the file in the skill folder.
func locate(home string, ref domain.SkillRef) (string, []byte, error) {
	if err := ref.Validate(); err != nil {
		return "", nil, err
	}
	parent := skillRootPath(home, ref.Root)
	path := filepath.Join(parent, ref.Folder, skillFileName)
	if _, err := os.Stat(path); err != nil {
		return "", nil, domain.ErrUnknownSkill
	}
	if !isWithin(home, parent) || !isWithin(parent, path) {
		return "", nil, domain.ErrSkillOutside
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", nil, fmt.Errorf("read the skill: %w", err)
	}
	return path, content, nil
}

// ReadSkill implements agenthome.Files.
func (Files) ReadSkill(home string, ref domain.SkillRef) (domain.SkillFile, error) {
	_, content, err := locate(home, ref)
	if err != nil {
		return domain.SkillFile{}, err
	}
	parsed := parseDocument(content)
	return domain.SkillFile{Skill: describeSkill(home, ref, parsed), Body: parsed.body}, nil
}

// CreateSkill implements agenthome.Files.
func (Files) CreateSkill(home string, root domain.SkillRoot, draft domain.SkillDraft) (domain.Skill, error) {
	if err := domain.ValidateSkillName(draft.Name); err != nil {
		return domain.Skill{}, err
	}
	ref := domain.SkillRef{Root: root, Folder: draft.Name}
	content, err := document{}.render(draft)
	if err != nil {
		return domain.Skill{}, err
	}
	parent := skillRootPath(home, root)
	if err := os.MkdirAll(home, 0o750); err != nil {
		return domain.Skill{}, fmt.Errorf("create the home: %w", err)
	}
	// a link on the way must not take the new folders out of the home
	if !isWithin(home, existing(parent)) {
		return domain.Skill{}, domain.ErrSkillOutside
	}
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return domain.Skill{}, fmt.Errorf("create the skill folder: %w", err)
	}
	folder := filepath.Join(parent, ref.Folder)
	if err := os.Mkdir(folder, 0o750); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return domain.Skill{}, domain.ErrSkillExists
		}
		return domain.Skill{}, fmt.Errorf("create the skill: %w", err)
	}
	if err := os.WriteFile(filepath.Join(folder, skillFileName), content, 0o600); err != nil {
		return domain.Skill{}, fmt.Errorf("write the skill: %w", err)
	}
	return describeSkill(home, ref, parseDocument(content)), nil
}

// SaveSkill implements agenthome.Files. A name that stays as the file has it keeps the folder.
func (Files) SaveSkill(home string, ref domain.SkillRef, draft domain.SkillDraft) (domain.Skill, error) {
	path, former, err := locate(home, ref)
	if err != nil {
		return domain.Skill{}, err
	}
	if err := domain.ValidateSkillName(draft.Name); err != nil {
		return domain.Skill{}, err
	}
	parsed := parseDocument(former)
	isRenamed := draft.Name != describeSkill(home, ref, parsed).Name && draft.Name != ref.Folder
	// a frontmatter that could not be read is part of the body the editor showed
	content, err := parsed.render(draft)
	if err != nil {
		return domain.Skill{}, err
	}
	if isRenamed {
		parent := skillRootPath(home, ref.Root)
		next := filepath.Join(parent, draft.Name)
		if _, err := os.Lstat(next); err == nil {
			return domain.Skill{}, domain.ErrSkillExists
		}
		if err := os.Rename(filepath.Join(parent, ref.Folder), next); err != nil {
			return domain.Skill{}, fmt.Errorf("rename the skill: %w", err)
		}
		ref.Folder = draft.Name
		path = filepath.Join(next, skillFileName)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return domain.Skill{}, fmt.Errorf("write the skill: %w", err)
	}
	return describeSkill(home, ref, parseDocument(content)), nil
}

// DeleteSkill implements agenthome.Files.
func (Files) DeleteSkill(home string, ref domain.SkillRef) error {
	path, _, err := locate(home, ref)
	if err != nil {
		return err
	}
	folder := filepath.Dir(path)
	if !isWithin(skillRootPath(home, ref.Root), folder) {
		return domain.ErrSkillOutside
	}
	if err := os.RemoveAll(folder); err != nil {
		return fmt.Errorf("delete the skill: %w", err)
	}
	return nil
}
