package studio

import (
	"slices"
	"strings"

	"telebrain/domain/project"
	"telebrain/domain/untrusted"
)

// Access is what a studio session is told it may reach: its studio folder and the projects of its studio as
// project.Accessible lists them. Unread is set when the projects could not be read.
type Access struct {
	Folder   string
	Projects []project.Project
	Unread   bool
}

// String states the folder, the projects with their paths, and what they allow.
func (access Access) String() string {
	folder := "工作室資料夾：" + access.Folder + "\n"
	if access.Unread {
		return folder + "讀不到這個工作室的專案清單：只能改工作室資料夾裡的檔案，不能執行指令；讀檔不限位置。"
	}
	if len(access.Projects) == 0 {
		return folder + "這個工作室沒有專案：只能改工作室資料夾裡的檔案，不能執行指令；讀檔不限位置。"
	}
	lines := make([]string, 0, len(access.Projects))
	for _, candidate := range access.Projects {
		mode := "唯讀"
		if candidate.Writable {
			mode = "可寫"
		}
		lines = append(lines, "- "+untrusted.Sanitize(candidate.Name)+"（"+mode+"）"+untrusted.Sanitize(candidate.Path))
	}
	text := folder + "工作室的專案：\n" + strings.Join(lines, "\n") + "\n只能改工作室資料夾與可寫專案裡的檔案；有可寫專案才能執行指令；讀檔不限位置。"
	if !slices.ContainsFunc(access.Projects, func(candidate project.Project) bool { return candidate.Writable }) {
		text += "目前沒有可寫專案，不能執行指令。"
	}
	return text
}

// ProjectsNotice tells an open PM the owner changed the projects of its studio. A running session keeps the projects it
// opened with.
func ProjectsNotice(access Access) string {
	return "[工作室通知] 擁有者改了這個工作室的專案，現在的清單：\n" + access.String() +
		"\n進行中的 worker 沿用開起來時的專案，新任務才用新清單；你自己能改的範圍也沿用開起來時的清單，換新的 PM 才用新的。"
}
