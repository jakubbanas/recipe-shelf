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
	"recipe-shelf/internal/model"
)

const geminiModel = "gemini-flash-latest"

// ExtractionResult is the structured output from Gemini.
type ExtractionResult struct {
	Title              *string
	Summary            *string
	Ingredients        []string
	Steps              []string
	IngredientSections []model.Section
	StepSections       []model.Section
	ImageURL           string
	SiteName           string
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
	Title              *string         `json:"title"`
	Summary            *string         `json:"summary"`
	Ingredients        []string        `json:"ingredients"`
	Steps              []string        `json:"steps"`
	IngredientSections []model.Section `json:"ingredient_sections"`
	StepSections       []model.Section `json:"step_sections"`
}

// Extract sends content to Gemini and returns structured recipe data.
func (e *GeminiExtractor) Extract(ctx context.Context, fetch fetcher.FetchResult) (ExtractionResult, error) {
	if e.apiKey == "" {
		return ExtractionResult{}, fmt.Errorf("GEMINI_API_KEY is not configured")
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	client, err := genai.NewClient(ctx, option.WithAPIKey(e.apiKey))
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("gemini client: %w", err)
	}
	defer client.Close()

	m := client.GenerativeModel(geminiModel)
	m.SetTemperature(0)

	var parts []genai.Part
	if len(fetch.ImageData) > 0 {
		parts = []genai.Part{
			genai.Blob{MIMEType: fetch.ImageMIMEType, Data: fetch.ImageData},
			genai.Text(buildImagePrompt()),
		}
	} else {
		parts = []genai.Part{genai.Text(buildPrompt(fetch.RawText))}
	}
	resp, err := m.GenerateContent(ctx, parts...)
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("gemini generate: %w", err)
	}

	text := responseText(resp)
	parsed, err := parseResponse(text)
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("gemini parse: %w (raw: %.200s)", err, text)
	}

	return ExtractionResult{
		Title:              parsed.Title,
		Summary:            parsed.Summary,
		Ingredients:        parsed.Ingredients,
		Steps:              parsed.Steps,
		IngredientSections: parsed.IngredientSections,
		StepSections:       parsed.StepSections,
		ImageURL:           fetch.ImageURL,
		SiteName:           fetch.SiteName,
	}, nil
}

func buildPrompt(content string) string {
	return `You are a recipe extraction assistant.
Extract recipe information from the following content and return ONLY valid JSON.

Content:
` + content + `

` + outputSpec
}

func buildImagePrompt() string {
	return `You are a recipe extraction assistant.
The attached image is a photo or screenshot of a recipe (e.g. a cookbook page, handwritten card, or social media post).
Read all recipe text visible in the image and return ONLY valid JSON.
If the image does not contain a recipe, return null title and empty arrays.

` + outputSpec
}

// outputSpec describes the JSON structure and extraction rules shared by all prompts.
const outputSpec = `Return JSON with this exact structure:
{
  "title": "string or null",
  "summary": "one sentence description or null",
  "ingredient_sections": [
    {
      "title": "Section name (e.g. 'Dough', 'Toppings', 'Sauce') or null if only one general component",
      "items": ["ingredient 1", "ingredient 2"]
    }
  ],
  "step_sections": [
    {
      "title": "Section name (e.g. 'Dough', 'Assembly', 'Baking') or null if only one general phase",
      "items": ["step 1", "step 2"]
    }
  ]
}

Rules:
- Multi-part recipes (e.g. pizza with dough and toppings, pie with crust and filling, salad with dressing, cake with frosting): ALWAYS separate ingredients and steps into distinct sections with clear titles (e.g. "Dough", "Toppings", "Sauce", "Crust", "Filling")
- Single-part recipes with no distinct components: use a single section with title null
- items under ingredient_sections: each item is a single ingredient and must always contain a quantity (and unit where applicable). Never list an ingredient without a quantity; if the quantity is not explicitly stated in the content, provide a reasonable estimate or specify "to taste" / "as needed" in the recipe's language
- items under step_sections: each item is one complete cooking instruction
- If a field cannot be determined, use null for strings or [] for arrays
- Output ONLY the JSON object, no other text`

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

	// Reconcile ingredients and ingredient_sections
	if len(r.IngredientSections) > 0 {
		var flat []string
		for _, s := range r.IngredientSections {
			flat = append(flat, s.Items...)
		}
		if len(r.Ingredients) == 0 {
			r.Ingredients = flat
		}
	} else if len(r.Ingredients) > 0 {
		r.IngredientSections = []model.Section{{Items: r.Ingredients}}
	}

	// Reconcile steps and step_sections
	if len(r.StepSections) > 0 {
		var flat []string
		for _, s := range r.StepSections {
			flat = append(flat, s.Items...)
		}
		if len(r.Steps) == 0 {
			r.Steps = flat
		}
	} else if len(r.Steps) > 0 {
		r.StepSections = []model.Section{{Items: r.Steps}}
	}

	return &r, nil
}
