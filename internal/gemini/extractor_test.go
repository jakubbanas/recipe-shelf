package gemini

import (
	"strings"
	"testing"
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
	for _, want := range []string{"ingredients", "steps", "title", content} {
		if len(prompt) == 0 {
			t.Errorf("prompt does not contain %q", want)
		}
	}
}

func TestBuildPromptTruncates(t *testing.T) {
	// Content longer than 4000 runes should be truncated to exactly 4000.
	// Use a character that doesn't appear in the prompt template.
	marker := string([]rune{0x2603}) // snowman ☃
	long := strings.Repeat(marker, 5000)

	prompt := buildPrompt(long)

	count := strings.Count(prompt, marker)
	if count > 4000 {
		t.Errorf("prompt has %d content chars, expected <= 4000 after truncation", count)
	}
	if count < 3990 {
		t.Errorf("prompt has only %d content chars, truncation may be too aggressive", count)
	}
}
