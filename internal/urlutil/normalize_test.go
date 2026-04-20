package urlutil_test

import (
	"testing"

	"recipe-shelf/internal/model"
	"recipe-shelf/internal/urlutil"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "strips utm params",
			input: "https://example.com/recipe?utm_source=ig&utm_campaign=food",
			want:  "https://example.com/recipe",
		},
		{
			name:  "strips fbclid",
			input: "https://www.seriouseats.com/pasta?fbclid=abc123",
			want:  "https://www.seriouseats.com/pasta",
		},
		{
			name:  "strips igshid",
			input: "https://www.instagram.com/reel/ABC/?igshid=xyz",
			want:  "https://www.instagram.com/reel/ABC",
		},
		{
			name:  "strips fragment",
			input: "https://example.com/recipe#jump-to-recipe",
			want:  "https://example.com/recipe",
		},
		{
			name:  "preserves non-tracking params in sorted order",
			input: "https://example.com/recipe?servings=4&print=true",
			want:  "https://example.com/recipe?print=true&servings=4",
		},
		{
			name:  "lowercases host",
			input: "https://WWW.ALLRECIPES.COM/recipe/123",
			want:  "https://www.allrecipes.com/recipe/123",
		},
		{
			name:  "strips trailing slash from non-root path",
			input: "https://example.com/recipe/",
			want:  "https://example.com/recipe",
		},
		{
			name:  "keeps root slash",
			input: "https://example.com/",
			want:  "https://example.com/",
		},
		{
			name:  "prepends https when scheme missing",
			input: "example.com/recipe",
			want:  "https://example.com/recipe",
		},
		{
			name:    "rejects ftp scheme",
			input:   "ftp://example.com/recipe",
			wantErr: true,
		},
		{
			name:    "rejects empty host",
			input:   "https://",
			wantErr: true,
		},
		{
			name:  "strips multiple tracking params, keeps real param",
			input: "https://blog.com/pasta?ref=ig&utm_medium=social&page=2",
			want:  "https://blog.com/pasta?page=2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := urlutil.Normalize(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Errorf("Normalize(%q) = %q, want error", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Errorf("Normalize(%q) unexpected error: %v", tt.input, err)
				return
			}
			if got != tt.want {
				t.Errorf("Normalize(%q)\n  got  %q\n  want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestDetectSource(t *testing.T) {
	tests := []struct {
		url  string
		want model.SourceType
	}{
		{"https://www.instagram.com/reel/ABC/", model.SourceInstagram},
		{"https://instagram.com/p/XYZ/", model.SourceInstagram},
		{"https://www.seriouseats.com/pasta-recipe", model.SourceBlog},
		{"https://bonappetit.com/recipe/chocolate-cake", model.SourceBlog},
		{"https://allrecipes.com/recipe/12345", model.SourceBlog},
	}

	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			got := urlutil.DetectSource(tt.url)
			if got != tt.want {
				t.Errorf("DetectSource(%q) = %q, want %q", tt.url, got, tt.want)
			}
		})
	}
}
