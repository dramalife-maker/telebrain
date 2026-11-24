package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"telebrain/domain/heartbeat"
)

// WithHeartbeat offers the heartbeat_* tools on the checklist file in directory and returns the tools.
func (tools *GeneralTools) WithHeartbeat(directory string) *GeneralTools {
	tools.checklist = filepath.Join(directory, heartbeat.File)
	return tools
}

// readChecklist reads the checklist file; missing is true when it does not exist.
func (tools *GeneralTools) readChecklist() (content string, missing bool, err error) {
	if tools.checklist == "" {
		return "", false, errors.New("心跳清單檔案路徑未設定。")
	}
	raw, err := os.ReadFile(tools.checklist)
	if errors.Is(err, os.ErrNotExist) {
		return "", true, nil
	}
	return string(raw), false, err
}

// writeChecklist replaces the checklist file through a temporary file of the same directory.
func (tools *GeneralTools) writeChecklist(content string) error {
	temporary := strings.TrimSuffix(tools.checklist, ".md") + ".md.tmp"
	if err := os.WriteFile(temporary, []byte(content), 0o644); err != nil {
		return err
	}
	return os.Rename(temporary, tools.checklist)
}

// HeartbeatList is heartbeat_list: the numbered items of the checklist.
func (tools *GeneralTools) HeartbeatList(context.Context) string {
	content, _, err := tools.readChecklist()
	if err != nil {
		return "錯誤：" + err.Error()
	}
	items := heartbeat.ListItems(content)
	if len(items) == 0 {
		return "目前沒有心跳清單項目（清單是空的）。"
	}
	lines := make([]string, 0, len(items))
	for index, item := range items {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, item))
	}
	return strings.Join(lines, "\n")
}

// HeartbeatAddArguments are the arguments of heartbeat_add.
type HeartbeatAddArguments struct {
	Text string `json:"text"`
}

// HeartbeatAdd is heartbeat_add: one item appended to the checklist; an item that is there is not added again.
func (tools *GeneralTools) HeartbeatAdd(_ context.Context, arguments HeartbeatAddArguments) string {
	content, missing, err := tools.readChecklist()
	if err != nil {
		return "錯誤：" + err.Error()
	}
	updated, item, exists, err := heartbeat.AddItem(content, missing, arguments.Text)
	switch {
	case err != nil:
		return "錯誤：" + err.Error()
	case exists:
		return "心跳清單已有這一項：" + item
	}
	if err := tools.writeChecklist(updated); err != nil {
		return "錯誤：" + err.Error()
	}
	return "已加入心跳清單：" + item
}

// HeartbeatRemoveArguments are the arguments of heartbeat_remove.
type HeartbeatRemoveArguments struct {
	Item string `json:"item"`
}

// HeartbeatRemove is heartbeat_remove: the item of a number of heartbeat_list, or of that exact text, is taken out.
func (tools *GeneralTools) HeartbeatRemove(_ context.Context, arguments HeartbeatRemoveArguments) string {
	content, _, err := tools.readChecklist()
	if err != nil {
		return "錯誤：" + err.Error()
	}
	updated, removed, err := heartbeat.RemoveItem(content, arguments.Item)
	if err != nil {
		return "錯誤：" + err.Error()
	}
	if err := tools.writeChecklist(updated); err != nil {
		return "錯誤：" + err.Error()
	}
	return "已從心跳清單移除：" + removed
}
