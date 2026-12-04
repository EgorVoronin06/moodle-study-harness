package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var toolDefinitions = json.RawMessage(`[
  {"type":"function","function":{"name":"list_files","description":"List entries in a directory.","parameters":{"type":"object","properties":{"path":{"type":"string","description":"Directory relative to the workspace, defaults to dot."}},"additionalProperties":false}}},
  {"type":"function","function":{"name":"read_file","description":"Read a UTF-8 text file.","parameters":{"type":"object","properties":{"path":{"type":"string","description":"Workspace-relative file path, using slash separators."}},"required":["path"],"additionalProperties":false}}},
  {"type":"function","function":{"name":"edit_file","description":"Replace one exact, unique fragment in an existing UTF-8 file. Read first and preserve exact line endings.","parameters":{"type":"object","properties":{"path":{"type":"string","description":"Workspace-relative file path."},"old":{"type":"string","description":"Exact nonempty fragment that occurs once."},"new":{"type":"string","description":"Replacement text. Empty string deletes the fragment."}},"required":["path","old","new"],"additionalProperties":false}}}
]`)

func ollamaChat(baseURL, model string) (chatFunc, error) {
	base, err := url.Parse(baseURL)
	if err != nil || base.Scheme != "http" || base.User != nil ||
		(base.Hostname() != "localhost" && base.Hostname() != "127.0.0.1" && base.Hostname() != "::1") ||
		(base.Path != "" && base.Path != "/") || base.RawQuery != "" || base.Fragment != "" {
		return nil, fmt.Errorf("Ollama URL must use localhost or a loopback IP over HTTP")
	}
	base.Path = "/api/chat"
	client := &http.Client{
		Timeout:       2 * time.Minute,
		Transport:     &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(ctx context.Context, history []message) (message, error) {
		payload := struct {
			Model    string          `json:"model"`
			Messages []message       `json:"messages"`
			Tools    json.RawMessage `json:"tools"`
			Stream   bool            `json:"stream"`
			Options  map[string]int  `json:"options"`
		}{Model: model, Messages: history, Tools: toolDefinitions, Options: map[string]int{"num_predict": 2048}}
		body, err := json.Marshal(payload)
		if err != nil {
			return message{}, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), bytes.NewReader(body))
		if err != nil {
			return message{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		response, err := client.Do(req)
		if err != nil {
			return message{}, fmt.Errorf("Ollama: %w", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			detail, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
			return message{}, fmt.Errorf("Ollama HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(detail)))
		}
		var result struct {
			Message message `json:"message"`
			Error   string  `json:"error"`
		}
		if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
			return message{}, fmt.Errorf("decode Ollama response: %w", err)
		}
		if result.Error != "" {
			return message{}, fmt.Errorf("Ollama: %s", result.Error)
		}
		return result.Message, nil
	}, nil
}
