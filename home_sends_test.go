package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// homeSendDirectories hold the production code that sends Telegram messages; services/telegram is the client itself and
// services/userclient sends as the owner's own account.
var homeSendDirectories = []string{"services", "application", "cmd"}

// homeSendMethods are the methods that send a message and can target the home chat.
var homeSendMethods = []string{"SendMessage", "SendInlineKeyboard", "SendInlineKeyboardHTML", "SendReply", "SendFile", "SendInlineKeyboardQuietly", "SendQuietly", "Send"}

// homeSends is every place that sends a chat message, as "file function", with the home topic it is marked with there.
// "caller" is a message marked by whoever gave the context: the place the owner wrote in, or 跟協調者聊天 when nothing
// did. A new place is added here once its topic is decided by the table of openspec telegram-home-topics.
var homeSends = map[string]string{
	"application/inbox/command/advice_thread.go Handle":   "caller",
	"services/brain/brain.go deliver":                     "caller",
	"services/brain/brain.go runHeldTurn":                 "caller",
	"services/brain/brain.go sendFiles":                   "caller",
	"services/brain/heartbeat.go deliverHeartbeat":        "caller",
	"services/brain/studio.go sendNotice":                 "Studio",
	"services/conversation/discussion.go SendReply":       "Inbox",
	"services/conversation/service.go reply":              "caller",
	"services/conversation/studio.go SendNotice":          "Studio",
	"services/coworker/owner.go askOwner":                 "Inbox",
	"services/coworker/owner.go post":                     "Inbox",
	"services/coworker/service.go say":                    "caller",
	"services/inbox/advice.go Notice":                     "Inbox",
	"services/inbox/advice.go deliverBatch":               "Inbox",
	"services/inbox/advice.go releaseHeld":                "Inbox",
	"services/inbox/advice_reeval.go replyToNotice":       "Inbox",
	"services/inbox/advice_tracking.go OfferNudge":        "Todos",
	"services/inbox/advice_tracking.go remindTracking":    "Todos",
	"services/inbox/habits.go sendStored":                 "Inbox",
	"services/inbox/telegram.go Notify":                   "caller",
	"services/inbox/telegram.go Send":                     "Todos",
	"services/inbox/telegram.go Tell":                     "Summaries",
	"services/scheduler/agent.go sendFile":                "Todos",
	"services/scheduler/followup.go deliverFollowupReply": "caller",
	"services/scheduler/scheduler.go sendTo":              "caller",
	"services/supervisor/supervisor.go greet":             "caller",
	"services/supervisor/supervisor.go runRunning":        "caller",
}

// sendsOf adds the sends in one file to found.
func sendsOf(path string, file *ast.File, found map[string]string) {
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction || function.Body == nil {
			continue
		}
		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall || len(call.Args) < 2 {
				return true
			}
			method, isMethod := call.Fun.(*ast.SelectorExpr)
			if !isMethod || !slices.Contains(homeSendMethods, method.Sel.Name) || !isChatSend(call, method.Sel.Name) {
				return true
			}
			topic := "caller"
			if mark, isMarked := call.Args[0].(*ast.CallExpr); isMarked {
				if to, isTo := mark.Fun.(*ast.SelectorExpr); isTo && to.Sel.Name == "To" && len(mark.Args) == 2 {
					if kind, isKind := mark.Args[1].(*ast.SelectorExpr); isKind {
						topic = kind.Sel.Name
					}
				}
			}
			key := path + " " + function.Name.Name
			// a function that replies in a coworker group and tells the owner is listed by what it tells the owner
			if former, seen := found[key]; !seen || former == "caller" {
				found[key] = topic
			}
			return true
		})
	}
}

// isChatSend tells a send of the messenger from other methods called Send or SendFile by its request type.
func isChatSend(call *ast.CallExpr, method string) bool {
	if method != "Send" && method != "SendFile" {
		return true
	}
	request, isLiteral := call.Args[1].(*ast.CompositeLit)
	if !isLiteral {
		if name, isName := call.Args[1].(*ast.Ident); isName {
			return name.Name == "request"
		}
		return false
	}
	kind, isQualified := request.Type.(*ast.SelectorExpr)
	return isQualified && (kind.Sel.Name == "SendRequest" || kind.Sel.Name == "SendFileRequest")
}

// Feature: 送到主場的訊息都說得出是哪一種
//
//	Scenario: 正式程式碼裡每個送訊息的地方都在分流表上，標的種類跟表一樣
//	  Given services、application、cmd 的正式程式碼
//	  When 找出每個送訊息的呼叫與它標的主場主題
//	  Then 跟 homeSends 完全一樣；多出來的要先決定去哪個主題
//
// spectra-scenario: telegram-home-topics / Each kind lands in its topic
func Test_HomeSends_AreMarkedWithTheirTopic(t *testing.T) {
	found := map[string]string{}
	for _, directory := range homeSendDirectories {
		err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			slashed := filepath.ToSlash(path)
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
				strings.HasPrefix(slashed, "services/telegram/") || strings.HasPrefix(slashed, "services/userclient/") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			sendsOf(slashed, file, found)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	for place, topic := range found {
		if want, isListed := homeSends[place]; !isListed || want != topic {
			t.Errorf("%s sends to %q, the table says %q", place, topic, want)
		}
	}
	for place := range homeSends {
		if _, exists := found[place]; !exists {
			t.Errorf("%s is in the table and sends nothing", place)
		}
	}
}
