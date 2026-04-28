package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"

	"recipe-shelf/internal/fetcher"
)

const model = "gemini-2.5-flash-lite"

// ExtractionResult is the structured output from Gemini.
type ExtractionResult struct {
	Title       *string
	Summary     *string
	Ingredients []string
	Steps       []string
	ImageURL    string
	SiteName    string
}

// Extractor is the interface for recipe extraction via Gemini.
type Extractor interface {
	Extract(ctx context.Context, fetch fetcher.FetchResult) (ExtractionResult, error)
}

// GeminiExtractor calls the Gemini API to extract recipe content.
type GeminiExtractor struct {
	apiKey string
}

// New creates a GeminiExtractor with the given API key.
func New(apiKey string) *GeminiExtractor {
	return &GeminiExtractor{apiKey: apiKey}
}

var jsonFenceRE = regexp.MustCompile("(?s)```(?:json)?\\s*(\\{.*?\\})\\s*```")
var jsonObjectRE = regexp.MustCompile("(?s)\\{.*\\}")

type geminiResponse struct {
	Title       *string  `json:"title"`
	Summary     *string  `json:"summary"`
	Ingredients []string `json:"ingredients"`
	Steps       []string `json:"steps"`
}

// Extract sends content to Gemini and returns structured recipe data.
func (e *GeminiExtractor) Extract(ctx context.Context, fetch fetcher.FetchResult) (ExtractionResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	client, err := genai.NewClient(ctx, option.WithAPIKey(e.apiKey))
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("gemini client: %w", err)
	}
	defer client.Close()

	m := client.GenerativeModel(model)
	m.SetTemperature(0)

	prompt := buildPrompt(fetch.RawText)
	resp, err := m.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("gemini generate: %w", err)
	}

	text := responseText(resp)
	parsed, err := parseResponse(text)
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("gemini parse: %w (raw: %.200s)", err, text)
	}

	return ExtractionResult{
		Title:       parsed.Title,
		Summary:     parsed.Summary,
		Ingredients: parsed.Ingredients,
		Steps:       parsed.Steps,
		ImageURL:    fetch.ImageURL,
		SiteName:    fetch.SiteName,
	}, nil
}

func buildPrompt(content string) string {
	const maxContent = 4000
	if len([]rune(content)) > maxContent {
		content = string([]rune(content)[:maxContent])
	}
	return `You are a recipe extraction assistant.
Extract recipe information from the following content and return ONLY valid JSON.

Content:
` + content + `

Return JSON with this exact structure:
{"title": "string or null", "summary": "one sentence description or null", "ingredients": ["ingredient 1", "ingredient 2"], "steps": ["step 1", "step 2"]}

Rules:
- ingredients: each item is a single ingredient with quantity and unit if present
- steps: each item is one complete cooking instruction
- If a field cannot be determined, use null for strings or [] for arrays
- Output ONLY the JSON object, no other text`
}

func responseText(resp *genai.GenerateContentResponse) string {
	if resp == nil || len(resp.Candidates) == 0 {
		return ""
	}
	c := resp.Candidates[0]
	if c.Content == nil {
		return ""
	}
	var parts []string
	for _, p := range c.Content.Parts {
		if t, ok := p.(genai.Text); ok {
			parts = append(parts, string(t))
		}
	}
	return strings.Join(parts, "")
}

func parseResponse(text string) (*geminiResponse, error) {
	text = strings.TrimSpace(text)

	// Strip markdown code fences if present.
	if m := jsonFenceRE.FindStringSubmatch(text); len(m) > 1 {
		text = m[1]
	} else if m := jsonObjectRE.FindString(text); m != "" {
		text = m
	}

	var r geminiResponse
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		return nil, fmt.Errorf("unmarshal: %w", err)
	}
	return &r, nil
}
