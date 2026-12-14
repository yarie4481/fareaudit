package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Gemini struct {
	APIKey string
	Model  string
	HTTP   *http.Client
}

type Content struct {
	Role  string `json:"role"`
	Parts []Part `json:"parts"`
}

type Part struct {
	Text             string            `json:"text,omitempty"`
	FunctionCall     *FunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *FunctionResponse `json:"functionResponse,omitempty"`
	ThoughtSignature string            `json:"thoughtSignature,omitempty"`
}

type FunctionCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
	ID   string          `json:"id,omitempty"`
}

type FunctionResponse struct {
	Name     string `json:"name"`
	Response any    `json:"response"`
	ID       string `json:"id,omitempty"`
}

func NewGemini(apiKey, model string) *Gemini {
	if model == "" {
		model = "gemini-3.5-flash-lite"
	}
	return &Gemini{
		APIKey: apiKey,
		Model:  model,
		HTTP:   &http.Client{Timeout: 90 * time.Second},
	}
}

func (g *Gemini) Enabled() bool {
	return g != nil && g.APIKey != ""
}

type generateReq struct {
	Contents          []Content        `json:"contents"`
	Tools             []map[string]any `json:"tools,omitempty"`
	SystemInstruction *Content         `json:"systemInstruction,omitempty"`
}

type generateResp struct {
	Candidates []struct {
		Content Content `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (g *Gemini) Generate(system string, contents []Content, tools []map[string]any) (Content, int, int, error) {
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", g.Model, g.APIKey)
	body := generateReq{
		Contents: contents,
		SystemInstruction: &Content{
			Parts: []Part{{Text: system}},
		},
	}
	if len(tools) > 0 {
		body.Tools = []map[string]any{{
			"functionDeclarations": tools,
		}}
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return Content{}, 0, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.HTTP.Do(req)
	if err != nil {
		return Content{}, 0, 0, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var out generateResp
	if err := json.Unmarshal(b, &out); err != nil {
		return Content{}, 0, 0, err
	}
	if out.Error != nil {
		return Content{}, 0, 0, fmt.Errorf("gemini: %s", out.Error.Message)
	}
	if resp.StatusCode >= 300 {
		return Content{}, 0, 0, fmt.Errorf("gemini http %d: %s", resp.StatusCode, string(b))
	}
	if len(out.Candidates) == 0 {
		return Content{}, 0, 0, fmt.Errorf("gemini: empty response: %s", string(b))
	}
	return out.Candidates[0].Content, out.UsageMetadata.PromptTokenCount, out.UsageMetadata.CandidatesTokenCount, nil
}
