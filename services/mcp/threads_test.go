package mcp

import (
	"testing"
	"time"

	sessionquery "telebrain/application/session/query"
	sessionfake "telebrain/application/session/unit_test/fake"
	"telebrain/domain/session"
)

// Feature: 補上排程的 thread
//
//	Scenario: 只有一個話題有 session 的聊天回傳該話題；主聊天、多個話題或沒有 session 都不補（go-schedules: Schedule data and tool parity）
//	  Given 聊天 1001 只有話題 55 的 session、聊天 2002 有話題 1 與 2、聊天 3003 只有主聊天、聊天 4004 沒有 session
//	  When 查各聊天唯一的話題
//	  Then 1001 回 55；2002、3003、4004 都沒有
func Test_SessionThreads_SoleThread(t *testing.T) {
	repository := sessionfake.NewSessions()
	agent := pointerTo("fake")
	thread := func(value string) *string { return &value }
	for _, record := range []session.Record{
		{ChatID: "1001", ThreadID: thread("55"), AgentSessionID: "a", Agent: agent},
		{ChatID: "2002", ThreadID: thread("1"), AgentSessionID: "b", Agent: agent},
		{ChatID: "2002", ThreadID: thread("2"), AgentSessionID: "c", Agent: agent},
		{ChatID: "3003", AgentSessionID: "d", Agent: agent},
	} {
		_ = repository.Upsert(t.Context(), record, time.Now())
	}
	threads := NewSessionThreads(sessionquery.NewListSessions(repository))

	one, hasOne := threads.SoleThread(t.Context(), "1001")
	_, hasMany := threads.SoleThread(t.Context(), "2002")
	_, hasMain := threads.SoleThread(t.Context(), "3003")
	_, hasNone := threads.SoleThread(t.Context(), "4004")

	if !hasOne || one != "55" || hasMany || hasMain || hasNone {
		t.Fatalf("one %q %v, many %v, main %v, none %v", one, hasOne, hasMany, hasMain, hasNone)
	}
}
