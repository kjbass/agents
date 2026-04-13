package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Anthropic calls the Anthropic Messages API.
type Anthropic struct {
	APIKey string
	Model  string
}

func NewAnthropic(apiKey, model string) *Anthropic {
	return &Anthropic{APIKey: apiKey, Model: model}
}

func (a *Anthropic) Generate(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error) {
	req := anthropicRequest{
		Model:     a.Model,
		MaxTokens: 4096,
	}

	for _, m := range messages {
		switch m.Role {
		case RoleSystem:
			req.System = m.Content
		case RoleUser:
			req.Messages = append(req.Messages, buildUserMessage(m))
		case RoleAssistant:
			req.Messages = append(req.Messages, buildAssistantMessage(m))
		}
	}

	for _, t := range tools {
		schema := json.RawMessage(t.InputSchema)
		req.Tools = append(req.Tools, anthropicTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: &schema,
		})
	}

	return a.send(ctx, req)
}

func buildUserMessage(m Message) anthropicMessage {
	if len(m.ToolResults) == 0 {
		return anthropicMessage{
			Role:    "user",
			Content: []anthropicContent{{Type: "text", Text: m.Content}},
		}
	}

	var content []anthropicContent
	for _, tr := range m.ToolResults {
		content = append(content, anthropicContent{
			Type:      "tool_result",
			ToolUseID: tr.ToolCallID,
			Content:   tr.Output,
			IsError:   tr.IsError,
		})
	}
	return anthropicMessage{Role: "user", Content: content}
}

func buildAssistantMessage(m Message) anthropicMessage {
	var content []anthropicContent
	if m.Content != "" {
		content = append(content, anthropicContent{Type: "text", Text: m.Content})
	}
	for _, tc := range m.ToolCalls {
		input := json.RawMessage(tc.Input)
		content = append(content, anthropicContent{
			Type:  "tool_use",
			ID:    tc.ID,
			Name:  tc.Name,
			Input: &input,
		})
	}
	return anthropicMessage{Role: "assistant", Content: content}
}

func (a *Anthropic) send(ctx context.Context, req anthropicRequest) (Message, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return Message{}, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return Message{}, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-API-Key", a.APIKey)
	httpReq.Header.Set("Anthropic-Version", "2023-06-01")

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return Message{}, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return Message{}, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return Message{}, fmt.Errorf("anthropic API error (status %d): %s", resp.StatusCode, respBody)
	}

	var apiResp anthropicResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return Message{}, fmt.Errorf("unmarshal response: %w", err)
	}

	return parseAnthropicResponse(apiResp), nil
}

func parseAnthropicResponse(resp anthropicResponse) Message {
	msg := Message{Role: RoleAssistant}

	for _, block := range resp.Content {
		switch block.Type {
		case "text":
			msg.Content += block.Text
		case "tool_use":
			input, _ := json.Marshal(block.Input)
			msg.ToolCalls = append(msg.ToolCalls, ToolCall{
				ID:    block.ID,
				Name:  block.Name,
				Input: string(input),
			})
		}
	}

	return msg
}

// Anthropic API types (unexported — internal to this package).

type anthropicRequest struct {
	Model     string             `json:"model"`
	MaxTokens int                `json:"max_tokens"`
	System    string             `json:"system,omitempty"`
	Messages  []anthropicMessage `json:"messages"`
	Tools     []anthropicTool    `json:"tools,omitempty"`
}

type anthropicMessage struct {
	Role    string             `json:"role"`
	Content []anthropicContent `json:"content"`
}

type anthropicContent struct {
	Type      string           `json:"type"`
	Text      string           `json:"text,omitempty"`
	ID        string           `json:"id,omitempty"`
	Name      string           `json:"name,omitempty"`
	Input     *json.RawMessage `json:"input,omitempty"`
	ToolUseID string           `json:"tool_use_id,omitempty"`
	Content   string           `json:"content,omitempty"`
	IsError   bool             `json:"is_error,omitempty"`
}

type anthropicTool struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	InputSchema *json.RawMessage `json:"input_schema"`
}

type anthropicResponse struct {
	Content []anthropicResponseBlock `json:"content"`
}

type anthropicResponseBlock struct {
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Input any    `json:"input,omitempty"`
}
