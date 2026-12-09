package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata" // IANA zone data for hosts without a system zone database
	"unicode/utf8"

	"telebrain/application/project/command"
	"telebrain/domain/entityref"
	"telebrain/domain/project"
	"telebrain/domain/relay"

	"pkg/taipei"
)

const (
	datetimeLayout  = "2006-01-02 15:04:05"
	datetimeExample = "2026-08-25 14:30:00"
	// maxSendFileBytes is the largest file send_file queues.
	maxSendFileBytes = 50 << 20
	// maxSendFileCaption is the longest caption of a file in characters.
	maxSendFileCaption = 1024
	// adjustLimit bounds every amount datetime_add takes, which keeps the arithmetic inside int64.
	adjustLimit = 1_000_000_000
	// yearLimit is the range of years of a result.
	yearLimit = 262143
)

// ProjectLister lists the projects.
type ProjectLister interface {
	Handle(ctx context.Context) ([]project.Project, error)
}

// ProjectProposer records the proposal of a project.
type ProjectProposer interface {
	Handle(ctx context.Context, name, path, description, reason string) (command.Proposed, error)
}

// FileQueue takes the files the agent sends.
type FileQueue interface {
	AppendFile(chatID string, threadID *string, path, caption string)
}

var _ FileQueue = (*relay.Relay)(nil)

// GeneralTools are the datetime_*, project_* and send_file tools. Every method answers with the text the brain reads,
// errors included.
type GeneralTools struct {
	projects ProjectLister
	propose  ProjectProposer
	files    FileQueue
	now      func() time.Time
	// checklist is the path of HEARTBEAT.md; empty offers no heartbeat tools.
	checklist string
	// targets tells the chats send_file must not send to.
	targets TargetSettings
}

// Refusing sets what tells the chats send_file must not send to and returns the tools.
func (tools *GeneralTools) Refusing(targets TargetSettings) *GeneralTools {
	tools.targets = targets
	return tools
}

// NewGeneralTools creates the tools; now is time.Now in production.
func NewGeneralTools(projects ProjectLister, propose ProjectProposer, files FileQueue, now func() time.Time) *GeneralTools {
	return &GeneralTools{projects: projects, propose: propose, files: files, now: now}
}

// zoneOf is the IANA zone called name; "" and "Local" are not IANA names.
func zoneOf(name string) (*time.Location, bool) {
	if name == "" || name == "Local" {
		return nil, false
	}
	location, err := time.LoadLocation(name)
	return location, err == nil
}

func formatMoment(moment time.Time, zone string) string {
	return fmt.Sprintf("%s, %s in %s", moment.Format(datetimeLayout), moment.Weekday(), zone)
}

// DatetimeNow is datetime_now: the time in Taiwan now.
func (tools *GeneralTools) DatetimeNow(context.Context) string {
	return formatMoment(taipei.In(tools.now()), taipei.Name)
}

// DatetimeConvertArguments are the arguments of datetime_convert.
type DatetimeConvertArguments struct {
	DateTime string `json:"date_time"`
	FromZone string `json:"from_zone"`
	ToZone   string `json:"to_zone"`
}

func badDatetime(text string) string {
	return fmt.Sprintf("錯誤：日期時間格式不對：%q。必須是 'YYYY-MM-DD HH:MM:SS'，例如 %q。", text, datetimeExample)
}

// DatetimeConvert is datetime_convert: a date and time of one IANA zone in another. An ambiguous time is the earlier one.
func (tools *GeneralTools) DatetimeConvert(_ context.Context, arguments DatetimeConvertArguments) string {
	from, fromOK := zoneOf(arguments.FromZone)
	if !fromOK {
		return fmt.Sprintf("錯誤：認不得的時區 %q。", arguments.FromZone)
	}
	to, toOK := zoneOf(arguments.ToZone)
	if !toOK {
		return fmt.Sprintf("錯誤：認不得的時區 %q。", arguments.ToZone)
	}
	local, err := time.Parse(datetimeLayout, strings.TrimSpace(arguments.DateTime))
	if err != nil {
		return badDatetime(arguments.DateTime)
	}
	zoned, exists := wallClockIn(local, from)
	if !exists {
		return fmt.Sprintf("錯誤：%q 在時區 %q 不存在（可能落在夏令時間跳點）。", arguments.DateTime, arguments.FromZone)
	}
	return formatMoment(zoned.In(to), arguments.ToZone)
}

// wallClockIn is the instant a wall clock reading (the fields of local) has in a zone: the earlier of two when the zone
// repeats the reading; exists is false when the zone skips it.
func wallClockIn(local time.Time, zone *time.Location) (instant time.Time, exists bool) {
	naive := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), 0, time.UTC)
	for _, probe := range []time.Time{naive.Add(-24 * time.Hour), naive, naive.Add(24 * time.Hour)} {
		_, offset := probe.In(zone).Zone()
		candidate := naive.Add(-time.Duration(offset) * time.Second)
		if candidate.In(zone).Format(datetimeLayout) != naive.Format(datetimeLayout) {
			continue
		}
		if !exists || candidate.Before(instant) {
			instant, exists = candidate, true
		}
	}
	return instant, exists
}

// DatetimeAddArguments are the arguments of datetime_add.
type DatetimeAddArguments struct {
	DateTime string `json:"date_time"`
	Days     *int64 `json:"days"`
	Hours    *int64 `json:"hours"`
	Minutes  *int64 `json:"minutes"`
	Months   *int64 `json:"months"`
	Years    *int64 `json:"years"`
}

func amount(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// DatetimeAdd is datetime_add: months and years first, by the calendar (a day past the end of the month becomes its last
// day), then days, hours and minutes.
func (tools *GeneralTools) DatetimeAdd(_ context.Context, arguments DatetimeAddArguments) string {
	base, err := time.Parse(datetimeLayout, strings.TrimSpace(arguments.DateTime))
	if err != nil {
		return badDatetime(arguments.DateTime)
	}
	const outOfRange = "錯誤：調整後的日期超出範圍。"
	for _, value := range []int64{amount(arguments.Days), amount(arguments.Hours), amount(arguments.Minutes), amount(arguments.Months), amount(arguments.Years)} {
		if value > adjustLimit || value < -adjustLimit {
			return outOfRange
		}
	}
	months := amount(arguments.Years)*12 + amount(arguments.Months)
	result := addMonths(base, int(months))
	minutes := amount(arguments.Days)*24*60 + amount(arguments.Hours)*60 + amount(arguments.Minutes)
	result = result.AddDate(0, 0, int(minutes/(24*60))).Add(time.Duration(minutes%(24*60)) * time.Minute)
	if result.Year() > yearLimit || result.Year() < -yearLimit {
		return outOfRange
	}
	return result.Format(datetimeLayout)
}

// addMonths moves moment by whole months and keeps the day when the month has it, else uses the last day of the month.
func addMonths(moment time.Time, months int) time.Time {
	total := moment.Year()*12 + int(moment.Month()) - 1 + months
	year, month := total/12, time.Month(total%12+1)
	if total%12 < 0 {
		year, month = total/12-1, time.Month(total%12+13)
	}
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(year, month, min(moment.Day(), last), moment.Hour(), moment.Minute(), moment.Second(), 0, time.UTC)
}

// projectListEntry is one project of the project_list answer; Path is the one send_file checks against, or the stored one
// when it cannot be resolved.
type projectListEntry struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Writable    bool   `json:"writable"`
	Description string `json:"description"`
}

// ProjectList is project_list: the enabled projects as the JSON {"projects":[...]}, with a hint when there is none.
func (tools *GeneralTools) ProjectList(ctx context.Context) string {
	listed, err := tools.projects.Handle(ctx)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	answer := struct {
		Projects []projectListEntry `json:"projects"`
		Hint     string             `json:"hint,omitempty"`
	}{Projects: []projectListEntry{}}
	for _, entry := range listed {
		if !entry.Enabled {
			continue
		}
		path, err := project.ResolvePath(entry.Path)
		if err != nil {
			path = entry.Path
		}
		answer.Projects = append(answer.Projects, projectListEntry{
			Name: entry.Name, Path: path, Writable: entry.Writable, Description: strings.TrimSpace(entry.Description),
		})
	}
	if len(answer.Projects) == 0 {
		answer.Hint = "還沒有註冊任何專案。可以用 project_propose 提議一個。"
	}
	encoded, err := json.Marshal(answer)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	return string(encoded)
}

// ProjectProposeArguments are the arguments of project_propose.
type ProjectProposeArguments struct {
	Name        string  `json:"name"`
	Path        string  `json:"path"`
	Reason      string  `json:"reason"`
	Description *string `json:"description"`
}

// ProjectPropose is project_propose: a proposal to register a project, which waits for the user's confirmation.
func (tools *GeneralTools) ProjectPropose(ctx context.Context, arguments ProjectProposeArguments) string {
	description := ""
	if arguments.Description != nil {
		description = *arguments.Description
	}
	proposed, err := tools.propose.Handle(ctx, arguments.Name, arguments.Path, description, arguments.Reason)
	switch {
	case err == nil:
		return fmt.Sprintf("已送出提議 %s：%s → %s（唯讀）。使用者確認之前不能派工到這個專案。", entityref.Format(entityref.Project, proposed.ID), proposed.Name, proposed.Path)
	case errors.Is(err, command.ErrProposalPending):
		return fmt.Sprintf("%q %s", proposed.Name, err)
	default:
		return "錯誤：" + err.Error()
	}
}

// SendFileArguments are the arguments of send_file.
type SendFileArguments struct {
	ChatID   FlexibleID `json:"chat_id"`
	Path     string     `json:"path"`
	ThreadID FlexibleID `json:"thread_id"`
	Caption  *string    `json:"caption"`
}

// SendFile is send_file: a file inside an enabled project, queued for the reply of the conversation.
func (tools *GeneralTools) SendFile(ctx context.Context, arguments SendFileArguments) string {
	chatID := strings.TrimSpace(string(arguments.ChatID))
	if chatID == "" {
		return "錯誤：chat_id 不能是空的。"
	}
	if refusal := refusedTarget(ctx, tools.targets, chatID); refusal != "" {
		return refusal
	}
	path := strings.TrimSpace(arguments.Path)
	if path == "" {
		return "錯誤：path 不能是空的。"
	}
	resolved, err := tools.sendablePath(ctx, path)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	caption := ""
	if arguments.Caption != nil {
		caption = strings.TrimSpace(*arguments.Caption)
		if utf8.RuneCountInString(caption) > maxSendFileCaption {
			caption = string([]rune(caption)[:maxSendFileCaption])
		}
	}
	var threadID *string
	if arguments.ThreadID != "" {
		thread := string(arguments.ThreadID)
		threadID = &thread
	}
	tools.files.AppendFile(chatID, threadID, resolved, caption)
	return "已排入檔案。"
}

// sendablePath is the final path, with symbolic links and junctions followed, of a regular file of at most 50 MiB that
// lies inside an enabled project; the path it returns is the one it checked. A path outside every enabled project is
// refused before the file is looked at, so the answer does not tell whether a file outside the projects exists.
func (tools *GeneralTools) sendablePath(ctx context.Context, path string) (string, error) {
	listed, err := tools.projects.Handle(ctx)
	if err != nil {
		return "", err
	}
	absolute, err := absolutePath(path)
	if err != nil {
		return "", errors.New("路徑不在任何已啟用的專案內。")
	}
	located, ok := project.RealPath(absolute)
	if !ok || !withinProject(listed, located) {
		return "", errors.New("路徑不在任何已啟用的專案內。")
	}
	info, err := os.Stat(located)
	switch {
	case err != nil:
		return "", errors.New("無法解析路徑；請傳絕對路徑。")
	case info.IsDir():
		return "", errors.New("路徑是目錄，不是檔案。")
	case !info.Mode().IsRegular():
		return "", errors.New("檔案不存在。")
	case info.Size() > maxSendFileBytes:
		return "", errors.New("檔案超過 50 MiB。")
	}
	return located, nil
}

// withinProject reports whether path is an enabled project directory or lies below one.
func withinProject(listed []project.Project, path string) bool {
	for _, entry := range listed {
		root, err := project.ResolvePath(entry.Path)
		if entry.Enabled && err == nil && (root == path || strictlyInside(root, path)) {
			return true
		}
	}
	return false
}

// absolutePath is the absolute form of path; a leading ~ is the home directory.
func absolutePath(path string) (string, error) {
	if rest, isHome := strings.CutPrefix(path, "~"); isHome && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		home := os.Getenv("HOME")
		if home == "" {
			home = os.Getenv("USERPROFILE")
		}
		if home != "" {
			path = home + rest
		}
	}
	return filepath.Abs(path)
}

// strictlyInside reports whether path lies below root; root itself is not inside.
func strictlyInside(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
