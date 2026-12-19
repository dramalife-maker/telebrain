// Package project holds the projects a conversation can be bound to: a directory the agent works in and the
// system prompt that goes with it.
package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"telebrain/domain/entityref"
)

// Project is a registered project.
type Project struct {
	ID          int64
	Name        string
	Path        string
	Aliases     []string
	Writable    bool
	Enabled     bool
	Description string
}

// Accessible are the enabled projects of listed whose id is one of ids, in the order of listed.
func Accessible(listed []Project, ids []int64) []Project {
	var accessible []Project
	for _, candidate := range listed {
		if candidate.Enabled && slices.Contains(ids, candidate.ID) {
			accessible = append(accessible, candidate)
		}
	}
	return accessible
}

// Draft is what is written when a project is created or replaced.
type Draft struct {
	Name        string
	Path        string
	Aliases     []string
	Writable    bool
	Enabled     bool
	Description string
}

// Error is a failure whose text is shown to the user as it is.
type Error struct {
	message  string
	notFound bool
}

func (err *Error) Error() string { return err.message }

// NewError is a refusal whose text the brain reads.
func NewError(message string) *Error { return &Error{message: message} }

// ErrEmptyName is a project without a name.
var ErrEmptyName = &Error{message: "name 不能是空的。"}

// NotFoundName is the failure of a name no project has.
func NotFoundName(name string) error {
	return &Error{message: fmt.Sprintf("找不到專案 %q。", name), notFound: true}
}

// NotFoundID is the failure of an id no project has.
func NotFoundID(id int64) error {
	return &Error{message: fmt.Sprintf("找不到專案 %s。", entityref.Format(entityref.Project, id)), notFound: true}
}

// DuplicateName is the failure of a name another project already has.
func DuplicateName(name string) error {
	return &Error{message: fmt.Sprintf("已經有一個專案叫 %q 了。", name)}
}

// IsNotFound reports whether err says that a project does not exist.
func IsNotFound(err error) bool {
	var projectErr *Error
	return errors.As(err, &projectErr) && projectErr.notFound
}

// Repository stores the projects.
type Repository interface {
	// List returns every project, enabled or not, ordered by name.
	List(ctx context.Context) ([]Project, error)
	// Get returns the project with id, or nil.
	Get(ctx context.Context, id int64) (*Project, error)
	// Find returns the project whose name equals name regardless of letter case, or nil.
	Find(ctx context.Context, name string) (*Project, error)
	// Create stores a project and returns its id; a name already in use is DuplicateName.
	Create(ctx context.Context, draft Draft, at time.Time) (int64, error)
	// Update replaces the fields of a project; a missing id is NotFoundID and a name already in use is DuplicateName.
	Update(ctx context.Context, id int64, draft Draft) error
	// Delete removes a project; a missing id is NotFoundID.
	Delete(ctx context.Context, id int64) error
	// SetWritable switches the writable flag of the project called name regardless of letter case; a missing name is NotFoundName.
	SetWritable(ctx context.Context, name string, writable bool) error
}

// ResolvePath turns path into an absolute path of an existing directory; a leading ~ is the home directory.
func ResolvePath(path string) (string, error) {
	expanded := expandHome(path)
	info, err := os.Stat(expanded)
	if err != nil || !info.IsDir() {
		return "", &Error{message: fmt.Sprintf("%s 不是一個存在的目錄。", expanded)}
	}
	absolute, err := filepath.Abs(expanded)
	if err != nil {
		return "", &Error{message: fmt.Sprintf("無法解析路徑 %s：%v", expanded, err)}
	}
	resolved, ok := RealPath(absolute)
	if !ok {
		return "", &Error{message: fmt.Sprintf("無法解析路徑 %s。", expanded)}
	}
	return resolved, nil
}

// expandHome replaces a leading ~ that stands alone or is followed by a separator with the home directory.
func expandHome(path string) string {
	rest, isHome := strings.CutPrefix(path, "~")
	if !isHome || (rest != "" && rest[0] != '/' && rest[0] != '\\') {
		return path
	}
	home := os.Getenv("HOME")
	if home == "" {
		home = os.Getenv("USERPROFILE")
	}
	if home == "" {
		return path
	}
	return home + rest
}
