package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentWithOllamaProtocol(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(path, []byte("status: draft\n"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model    string
			Messages []message
			Tools    []json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil ||
			r.Method != "POST" || r.URL.Path != "/api/chat" || request.Model != "workshop-test" ||
			len(request.Messages) < 2 || len(request.Tools) != 3 {
			t.Errorf("unexpected model request: %v, %s %s, %+v", err, r.Method, r.URL.Path, request)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if len(request.Messages) > 2 {
			call := request.Messages[len(request.Messages)-2]
			result := request.Messages[len(request.Messages)-1]
			if call.Role != "assistant" || len(call.ToolCalls) != 1 ||
				result.Role != "tool" || call.ToolCalls[0].Function.Name != result.ToolName {
				t.Error("tool result did not follow its assistant call")
				http.Error(w, "missing tool result", http.StatusBadRequest)
				return
			}
		}
		reply, err := scriptedReply(request.Messages[len(request.Messages)-1])
		if err != nil {
			t.Error(err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]message{"message": reply}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	chat, err := ollamaChat(server.URL, "workshop-test")
	if err != nil {
		t.Fatal(err)
	}
	var trace strings.Builder
	if _, err := runAgent(t.Context(), root, chat, "Change status: draft to status: ready.", &trace); err != nil {
		t.Fatal(err)
	}
	if trace.String() != "\"list_files\": OK\n\"read_file\": OK\n\"edit_file\": OK\n" {
		t.Fatalf("unexpected tool sequence: %q", trace.String())
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "status: ready\n" {
		t.Fatalf("unexpected deliverable %q: %v", content, err)
	}
}

func scriptedReply(last message) (message, error) {
	reply := message{Role: "assistant"}
	var name, args string
	switch last.ToolName {
	case "":
		name, args = "list_files", `{}`
	case "list_files":
		if last.Content == `["note.txt"]` {
			name, args = "read_file", `{"path":"note.txt"}`
		}
	case "read_file":
		if last.Content == "status: draft\n" {
			name, args = "edit_file", `{"path":"note.txt","old":"status: draft","new":"status: ready"}`
		}
	case "edit_file":
		if last.Content == "Replaced one fragment in note.txt" {
			reply.Content = "Updated note.txt."
			return reply, nil
		}
	}
	if name == "" {
		return message{}, fmt.Errorf("unexpected response from %q: %q", last.ToolName, last.Content)
	}
	var call toolCall
	call.Function.Name, call.Function.Arguments = name, json.RawMessage(args)
	reply.ToolCalls = []toolCall{call}
	return reply, nil
}

func TestUnsafeOrAmbiguousEditsLeaveFileIntact(t *testing.T) {
	dir := t.TempDir()
	original := []byte("aaa\r\n")
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), original, 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, args := range []string{
		`{"path":"../note.txt","old":"aaa","new":"b"}`,
		`{"path":"note.txt","old":"aa","new":"b"}`,
		`{"path":"note.txt","old":"aaa"}`,
	} {
		if _, err := executeTool(root, "edit_file", json.RawMessage(args)); err == nil {
			t.Errorf("accepted invalid edit %s", args)
		}
	}
	content, err := root.ReadFile("note.txt")
	if err != nil || string(content) != string(original) {
		t.Fatalf("unexpected file content %q: %v", content, err)
	}
	if _, err := executeTool(root, "edit_file", json.RawMessage(`{"path":"note.txt","old":"aaa","new":""}`)); err != nil {
		t.Fatal(err)
	}
	content, err = root.ReadFile("note.txt")
	if err != nil || string(content) != "\r\n" {
		t.Fatalf("empty replacement or CRLF handling failed: %q, %v", content, err)
	}
}

func TestToolBudget(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	chat := func(_ context.Context, _ []message) (message, error) {
		var call toolCall
		call.Function.Name = "list_files"
		call.Function.Arguments = json.RawMessage(`{}`)
		return message{Role: "assistant", ToolCalls: []toolCall{call}}, nil
	}
	if _, err := runAgent(t.Context(), root, chat, "loop", io.Discard); err == nil ||
		!strings.Contains(err.Error(), "budget exhausted") {
		t.Fatalf("expected tool budget error, got %v", err)
	}
}
