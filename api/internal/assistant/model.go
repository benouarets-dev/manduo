// Package assistant ist der KI-Assistent in Manduo: Aufträge laufen im Worker, rufen über
// Werkzeuge die normale API im Namen der Person auf und halten an, sobald eine Frage oder
// Freigabe nötig ist. Finale Aktionen (Festsetzen, Versenden, Löschen) sind nicht erreichbar.
package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/benouarets-dev/manduo/api/internal/config"
)

// Message ist eine Nachricht im Chat-Format (Mistral/OpenAI).
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolSpec beschreibt ein Werkzeug für das Modell.
type ToolSpec struct {
	Type     string       `json:"type"`
	Function FunctionSpec `json:"function"`
}

type FunctionSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// Completion ist die Antwort des Modells samt Verbrauch.
type Completion struct {
	Message      Message
	InputTokens  int64
	OutputTokens int64
}

// Model ist die schmale Schnittstelle zum Sprachmodell; Tests ersetzen sie.
type Model interface {
	Complete(ctx context.Context, messages []Message, tools []ToolSpec) (Completion, error)
}

// ErrUnavailable meldet, dass kein Modell konfiguriert ist.
var ErrUnavailable = errors.New("assistant model unavailable")

// Gateway spricht eine Mistral-kompatible Chat-Completions-API an. In Produktion ist das das
// opngw-Binding `ai` (AI-Gateway mit Anbieter-Schlüssel, Nutzung und Ratenlimits); lokal kann
// MANDUO_AI_URL direkt auf https://api.mistral.ai zeigen.
type Gateway struct {
	BaseURL string
	Token   string
	Model   string
	HTTP    *http.Client
}

// GatewayFromEnv liest MANDUO_AI_URL, MANDUO_AI_TOKEN und MANDUO_ASSISTANT_MODEL
// (Standard: mistral-medium-latest). Ohne Adresse ist der Assistent nicht verfügbar.
func GatewayFromEnv() *Gateway {
	base := config.Env("MANDUO_AI_URL")
	if base == "" {
		return nil
	}
	model := config.Env("MANDUO_ASSISTANT_MODEL")
	if model == "" {
		model = "mistral-medium-latest"
	}
	return &Gateway{BaseURL: base, Token: config.Env("MANDUO_AI_TOKEN"), Model: model,
		HTTP: &http.Client{Timeout: 120 * time.Second}}
}

// RetryableError kennzeichnet vorübergehende Fehler (Ratenlimit, Serverfehler, Netzwerk).
type RetryableError struct{ Err error }

func (e RetryableError) Error() string { return e.Err.Error() }
func (e RetryableError) Unwrap() error { return e.Err }

func (m *Gateway) Complete(ctx context.Context, messages []Message, tools []ToolSpec) (Completion, error) {
	if m == nil || m.BaseURL == "" {
		return Completion{}, ErrUnavailable
	}
	payload := map[string]any{
		"model":       m.Model,
		"messages":    messages,
		"temperature": 0.2,
		"max_tokens":  2048,
	}
	if len(tools) > 0 {
		payload["tools"] = tools
		payload["tool_choice"] = "auto"
		payload["parallel_tool_calls"] = false
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Completion{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(m.BaseURL, "/")+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Completion{}, err
	}
	if m.Token != "" {
		req.Header.Set("Authorization", "Bearer "+m.Token)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := m.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return Completion{}, RetryableError{fmt.Errorf("KI-Dienst nicht erreichbar: %w", err)}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return Completion{}, RetryableError{err}
	}
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return Completion{}, RetryableError{fmt.Errorf("KI-Dienst antwortet mit %d", res.StatusCode)}
	}
	if res.StatusCode >= 400 {
		return Completion{}, fmt.Errorf("KI-Dienst lehnt die Anfrage ab (%d): %s", res.StatusCode, truncate(string(raw), 300))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content   json.RawMessage `json:"content"`
				ToolCalls []ToolCall      `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return Completion{}, fmt.Errorf("KI-Dienst liefert keine verwertbare Antwort")
	}
	msg := out.Choices[0].Message
	c := Completion{
		Message:      Message{Role: "assistant", Content: contentText(msg.Content), ToolCalls: msg.ToolCalls},
		InputTokens:  out.Usage.PromptTokens,
		OutputTokens: out.Usage.CompletionTokens,
	}
	for i := range c.Message.ToolCalls {
		if c.Message.ToolCalls[i].Type == "" {
			c.Message.ToolCalls[i].Type = "function"
		}
	}
	return c, nil
}

// contentText akzeptiert Text oder eine Liste von Textblöcken.
func contentText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			if p.Type == "text" {
				b.WriteString(p.Text)
			}
		}
		return b.String()
	}
	return ""
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + " …"
}
