package contracttests

import (
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: datetime-tools
func Test_DatetimeTools_NowConvertAdd(t *testing.T) {
	verifies(t, "datetime-tools", "datetime_now returns the configured timezone's current time")
	verifies(t, "datetime-tools", "datetime_convert converts a date-time string between IANA timezones")
	verifies(t, "datetime-tools", "datetime_add mutates a date-time string with calendar-aware arithmetic")
	verifies(t, "datetime-tools", "datetime tools are registered in the builtin MCP tool whitelist")

	ctx, inst := startWith(t, harness.Options{MutateConfig: withFastScheduler})
	client := inst.NewMCPClient(ctx, t)

	now := inst.CallTool(ctx, t, client, "datetime_now", nil)
	if !strings.Contains(now, "Asia/Taipei") {
		t.Fatalf("datetime_now = %q", now)
	}
	if strings.Contains(now, " UTC") && !strings.Contains(now, "Asia/Taipei") {
		t.Fatalf("datetime_now must not prefer raw UTC: %q", now)
	}
	// Rough check: returned clock is within a few minutes of local now.
	loc := locationOrTaipei()
	local := time.Now().In(loc).Format("2006-01-02 15:04")
	if !strings.Contains(now, local[:13]) { // YYYY-MM-DD HH
		// Allow minute boundary: try previous minute too.
		prev := time.Now().In(loc).Add(-time.Minute).Format("2006-01-02 15:04")
		if !strings.Contains(now, local) && !strings.Contains(now, prev) {
			t.Fatalf("datetime_now %q not near %s", now, local)
		}
	}

	converted := inst.CallTool(ctx, t, client, "datetime_convert", map[string]any{
		"date_time": "2026-01-01 00:00:00",
		"from_zone": "Asia/Taipei",
		"to_zone":   "UTC",
	})
	if !strings.Contains(converted, "2025-12-31 16:00:00") || !strings.Contains(converted, "Wednesday") || !strings.Contains(converted, "UTC") {
		t.Fatalf("convert Taipei→UTC = %q", converted)
	}
	boundary := inst.CallTool(ctx, t, client, "datetime_convert", map[string]any{
		"date_time": "2026-01-01 08:00:00",
		"from_zone": "Asia/Taipei",
		"to_zone":   "UTC",
	})
	if !strings.Contains(boundary, "2026-01-01 00:00:00") {
		t.Fatalf("convert boundary = %q", boundary)
	}
	badZone := inst.CallTool(ctx, t, client, "datetime_convert", map[string]any{
		"date_time": "2026-01-01 00:00:00",
		"from_zone": "Not/AZone",
		"to_zone":   "UTC",
	})
	if !strings.Contains(badZone, "錯誤") || !strings.Contains(badZone, "Not/AZone") {
		t.Fatalf("bad zone = %q", badZone)
	}
	badFmt := inst.CallTool(ctx, t, client, "datetime_convert", map[string]any{
		"date_time": "01/01/2026",
		"from_zone": "UTC",
		"to_zone":   "Asia/Taipei",
	})
	if !strings.Contains(badFmt, "錯誤") || !strings.Contains(badFmt, "YYYY-MM-DD HH:MM:SS") {
		t.Fatalf("bad format = %q", badFmt)
	}
	dst := inst.CallTool(ctx, t, client, "datetime_convert", map[string]any{
		"date_time": "2026-03-08 02:30:00",
		"from_zone": "America/New_York",
		"to_zone":   "UTC",
	})
	if !strings.Contains(dst, "錯誤") {
		t.Fatalf("DST gap = %q", dst)
	}

	added := inst.CallTool(ctx, t, client, "datetime_add", map[string]any{
		"date_time": "2026-01-31 10:00:00",
		"months":    1,
		"hours":     2,
		"minutes":   -30,
	})
	if strings.TrimSpace(added) != "2026-02-28 11:30:00" {
		t.Fatalf("datetime_add = %q", added)
	}
	neg := inst.CallTool(ctx, t, client, "datetime_add", map[string]any{
		"date_time": "2026-03-15 12:00:00",
		"years":     -1,
		"months":    2,
		"days":      1,
	})
	// years*12+months = -10 → 2025-05-15 then +1 day → 2025-05-16
	if strings.TrimSpace(neg) != "2025-05-16 12:00:00" {
		t.Fatalf("datetime_add years/months = %q", neg)
	}
	badAdd := inst.CallTool(ctx, t, client, "datetime_add", map[string]any{
		"date_time": "nope",
		"days":      1,
	})
	if !strings.Contains(badAdd, "錯誤") || !strings.Contains(badAdd, "YYYY-MM-DD HH:MM:SS") {
		t.Fatalf("bad add format = %q", badAdd)
	}
	overflow := inst.CallTool(ctx, t, client, "datetime_add", map[string]any{
		"date_time": "9999-01-01 00:00:00",
		"years":     300000,
	})
	if !strings.Contains(overflow, "錯誤") || !strings.Contains(overflow, "超出範圍") {
		t.Fatalf("overflow = %q", overflow)
	}
}
