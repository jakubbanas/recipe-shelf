package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"google.golang.org/genai"

	"recipe-shelf/internal/fetcher"
	"recipe-shelf/internal/model"
)

const geminiModel = "gemini-4-hydrogen"

var recipeSchema = &genai.Schema{
	Type: genai.TypeObject,
	Properties: map[string]*genai.Schema{
		"title": {
			Type:        genai.TypeString,
			Nullable:    genai.Ptr(true),
			Description: "Recipe title, or null if not a recipe.",
		},
		"summary": {
			Type:        genai.TypeString,
			Nullable:    genai.Ptr(true),
			Description: "One sentence description, or null if unavailable.",
		},
		"ingredient_sections": {
			Type: genai.TypeArray,
			Items: &genai.Schema{
				Type: genai.TypeObject,
				Properties: map[string]*genai.Schema{
					"title": {
						Type:        genai.TypeString,
						Nullable:    genai.Ptr(true),
						Description: "Section name (e.g. 'Dough', 'Toppings', 'Sauce') or null if only one general component.",
					},
					"items": {
						Type:        genai.TypeArray,
						Items:       &genai.Schema{Type: genai.TypeString},
						Description: "Single ingredients, each including a quantity and unit where applicable.",
					},
				},
				Required: []string{"items"},
			},
		},
		"step_sections": {
			Type: genai.TypeArray,
			Items: &genai.Schema{
				Type: genai.TypeObject,
				Properties: map[string]*genai.Schema{
					"title": {
						Type:        genai.TypeString,
						Nullable:    genai.Ptr(true),
						Description: "Section name (e.g. 'Dough', 'Assembly', 'Baking') or null if only one general phase.",
					},
					"items": {
						Type:        genai.TypeArray,
						Items:       &genai.Schema{Type: genai.TypeString},
						Description: "Complete cooking instruction steps.",
					},
				},
				Required: []string{"items"},
			},
		},
	},
	Required: []string{"title", "summary", "ingredient_sections", "step_sections"},
}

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

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  e.apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("gemini client: %w", err)
	}

	var parts []*genai.Part
	if len(fetch.ImageData) > 0 {
		parts = []*genai.Part{
			genai.NewPartFromBytes(fetch.ImageData, fetch.ImageMIMEType),
			genai.NewPartFromText(buildImagePrompt()),
		}
	} else {
		parts = []*genai.Part{genai.NewPartFromText(buildPrompt(fetch.RawText))}
	}
	contents := []*genai.Content{genai.NewContentFromParts(parts, genai.RoleUser)}

	resp, err := client.Models.GenerateContent(ctx, geminiModel, contents, &genai.GenerateContentConfig{
		Temperature:      genai.Ptr(float32(0)),
		ResponseMIMEType: "application/json",
		ResponseSchema:   recipeSchema,
	})
	if err != nil {
		return ExtractionResult{}, fmt.Errorf("gemini generate: %w", err)
	}

	var text string
	if resp != nil {
		text = resp.Text()
	}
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
