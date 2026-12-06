package heartbeat

import (
	"fmt"
	"strings"
)

// ToneInstruction is the tone the owner asked of heartbeat messages.
const ToneInstruction = "語氣要求：清楚直接；條列、讓人一眼能掃完；不誇大、不用聳動或標題黨的字眼。"

const findingsHeader = "系統找到的事（事實，請合成一則簡短提醒；沒必要提醒就回 HEARTBEAT_OK）："

// BuildPresetPrompt is the prompt of a turn that has findings or a checklist. listed are the findings the prompt
// carries, at most MaxFindingsPerMessage; the rest wait for a later tick. Without findings it is BuildPrompt.
func BuildPresetPrompt(checklist string, findings []Finding) (prompt string, listed []Finding) {
	if len(findings) == 0 {
		return BuildPrompt(checklist), nil
	}
	listed = findings[:min(len(findings), MaxFindingsPerMessage)]
	var text strings.Builder
	text.WriteString("[heartbeat] 這是定時心跳，不是使用者訊息。不要推測或重做先前對話中的舊任務。\n\n")
	text.WriteString(findingsHeader + "\n")
	for _, finding := range listed {
		text.WriteString("- " + finding.Facts + "\n")
	}
	if rest := len(findings) - len(listed); rest > 0 {
		fmt.Fprintf(&text, "（還有 %d 件之後再提，這則不用提。）\n", rest)
	}
	text.WriteString("\n" + ToneInstruction + "\n")
	if !IsEmptyChecklist(checklist) {
		text.WriteString("\n另外，嚴格依照下列 HEARTBEAT.md 清單逐項檢查並處理：\n\n" + checklist)
	}
	return text.String(), listed
}
