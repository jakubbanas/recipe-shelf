package gemini

import (
	"context"
	"strings"
	"testing"

	"recipe-shelf/internal/fetcher"
)

func TestParseResponse(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantTitle    string
		wantSummary  string
		wantIngCount int
		wantStepCount int
		wantErr      bool
	}{
		{
			name: "multi-section recipe (pizza dough and toppings)",
			input: `{
				"title": "Neapolitan Pizza",
				"summary": "Crispy pizza with homemade dough.",
				"ingredient_sections": [
					{"title": "Dough", "items": ["500g flour", "325ml water", "7g yeast", "10g salt"]},
					{"title": "Toppings", "items": ["200g tomato sauce", "250g mozzarella", "fresh basil"]}
				],
				"step_sections": [
					{"title": "Dough", "items": ["Mix ingredients.", "Knead dough.", "Proof 2 hours."]},
					{"title": "Baking", "items": ["Shape dough.", "Add toppings.", "Bake at 250C."]}
				]
			}`,
			wantTitle:     "Neapolitan Pizza",
			wantSummary:   "Crispy pizza with homemade dough.",
			wantIngCount:  7,
			wantStepCount: 6,
		},
		{
			name: "clean JSON",
			input: `{"title":"Spaghetti Carbonara","summary":"A classic Italian pasta dish.","ingredients":["200g spaghetti","100g guanciale","2 eggs"],"steps":["Boil pasta.","Fry guanciale.","Mix eggs with pasta."]}`,
			wantTitle:     "Spaghetti Carbonara",
			wantSummary:   "A classic Italian pasta dish.",
			wantIngCount:  3,
			wantStepCount: 3,
		},
		{
			name: "JSON in markdown fence",
			input: "```json\n{\"title\":\"Pasta\",\"summary\":\"Simple.\",\"ingredients\":[\"pasta\"],\"steps\":[\"boil\"]}\n```",
			wantTitle:     "Pasta",
			wantIngCount:  1,
			wantStepCount: 1,
		},
		{
			name: "JSON in generic code fence",
			input: "```\n{\"title\":\"Pasta\",\"summary\":null,\"ingredients\":[\"pasta\"],\"steps\":[\"boil\"]}\n```",
			wantTitle:     "Pasta",
			wantIngCount:  1,
			wantStepCount: 1,
		},
		{
			name: "null title and summary",
			input: `{"title":null,"summary":null,"ingredients":["pasta"],"steps":["boil"]}`,
			wantIngCount:  1,
			wantStepCount: 1,
		},
		{
			name:    "invalid JSON",
			input:   "sorry, I cannot extract this recipe",
			wantErr: true,
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseResponse(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Errorf("parseResponse(%q) expected error, got nil", tt.input)
				}
				return
			}
			if err != nil {
				t.Errorf("parseResponse(%q) unexpected error: %v", tt.input, err)
				return
			}
			if tt.wantTitle != "" {
				if got.Title == nil || *got.Title != tt.wantTitle {
					t.Errorf("title: got %v, want %q", got.Title, tt.wantTitle)
				}
			}
			if tt.wantSummary != "" {
				if got.Summary == nil || *got.Summary != tt.wantSummary {
					t.Errorf("summary: got %v, want %q", got.Summary, tt.wantSummary)
				}
			}
			if len(got.Ingredients) != tt.wantIngCount {
				t.Errorf("ingredients: got %d, want %d", len(got.Ingredients), tt.wantIngCount)
			}
			if len(got.Steps) != tt.wantStepCount {
				t.Errorf("steps: got %d, want %d", len(got.Steps), tt.wantStepCount)
			}
		})
	}
}

func TestBuildPrompt(t *testing.T) {
	// Prompt should contain the content and the expected JSON structure.
	content := "Mix flour and eggs. Bake at 180C."
	prompt := buildPrompt(content)

	if prompt == "" {
		t.Error("buildPrompt returned empty string")
	}
	for _, want := range []string{"ingredients", "steps", "title", content, "must always contain a quantity"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt does not contain %q", want)
		}
	}
}

func TestExtract_MissingAPIKey(t *testing.T) {
	e := New("")
	_, err := e.Extract(context.Background(), fetcher.FetchResult{RawText: "test content"})
	if err == nil {
		t.Fatal("expected error for empty API key, got nil")
	}
	if !strings.Contains(err.Error(), "GEMINI_API_KEY") {
		t.Errorf("expected error to mention GEMINI_API_KEY, got: %v", err)
	}
}

func TestBuildImagePrompt(t *testing.T) {
	prompt := buildImagePrompt()
	for _, want := range []string{"image", "ingredient_sections", "step_sections", "must always contain a quantity"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("image prompt does not contain %q", want)
		}
	}
}

func TestRecipeSchema(t *testing.T) {
	if geminiModel != "gemini-4-hydrogen" {
		t.Fatalf("geminiModel = %q, want gemini-4-hydrogen", geminiModel)
	}
	for _, field := range []string{"title", "summary", "ingredient_sections", "step_sections"} {
		if _, ok := recipeSchema.Properties[field]; !ok {
			t.Errorf("recipeSchema missing property %q", field)
		}
	}
}
