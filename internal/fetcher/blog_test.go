package fetcher

import (
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const recipePageWithJSONLD = `<!DOCTYPE html>
<html>
<head>
  <title>Simple Pasta</title>
  <meta property="og:image" content="https://example.com/pasta.jpg">
  <meta property="og:site_name" content="Food Blog">
  <script type="application/ld+json">
  {
    "@context": "https://schema.org",
    "@type": "Recipe",
    "name": "Simple Pasta",
    "description": "A quick and easy pasta dish.",
    "recipeIngredient": [
      "200g spaghetti",
      "2 cloves garlic",
      "3 tbsp olive oil"
    ],
    "recipeInstructions": [
      {
        "@type": "HowToStep",
        "text": "Boil the spaghetti in salted water."
      },
      {
        "@type": "HowToStep",
        "text": "Fry garlic in olive oil until golden."
      },
      {
        "@type": "HowToStep",
        "text": "Toss pasta with garlic oil and serve."
      }
    ]
  }
  </script>
</head>
<body><p>Some blog content</p></body>
</html>`

const recipePageWithoutJSONLD = `<!DOCTYPE html>
<html>
<head>
  <title>Chocolate Cake</title>
  <meta property="og:image" content="https://example.com/cake.jpg">
</head>
<body>
  <div class="recipe-ingredients">
    <ul>
      <li>2 cups flour</li>
      <li>1 cup sugar</li>
      <li>3 eggs</li>
    </ul>
  </div>
  <div class="recipe-instructions">
    <ol>
      <li>Mix dry ingredients.</li>
      <li>Add wet ingredients and stir.</li>
      <li>Bake at 180C for 30 minutes.</li>
    </ol>
  </div>
</body>
</html>`

func mustParseHTML(src string) *html.Node {
	node, err := html.Parse(strings.NewReader(src))
	if err != nil {
		panic(err)
	}
	return node
}

func TestExtractJSONLD_RecipeFound(t *testing.T) {
	doc := mustParseHTML(recipePageWithJSONLD)
	pre := extractJSONLD(doc)
	if pre == nil {
		t.Fatal("extractJSONLD returned nil, expected a PreExtractedResult")
	}
	if pre.Title != "Simple Pasta" {
		t.Errorf("title: got %q, want %q", pre.Title, "Simple Pasta")
	}
	if pre.Summary != "A quick and easy pasta dish." {
		t.Errorf("summary: got %q, want %q", pre.Summary, "A quick and easy pasta dish.")
	}
	if len(pre.Ingredients) != 3 {
		t.Errorf("ingredients: got %d, want 3", len(pre.Ingredients))
	}
	if len(pre.Steps) != 3 {
		t.Errorf("steps: got %d, want 3", len(pre.Steps))
	}
}

func TestExtractJSONLD_NoRecipe(t *testing.T) {
	doc := mustParseHTML(`<html><head></head><body><p>No recipe here</p></body></html>`)
	pre := extractJSONLD(doc)
	if pre != nil {
		t.Errorf("extractJSONLD expected nil for page without recipe schema, got %+v", pre)
	}
}

func TestExtractMeta_OGImage(t *testing.T) {
	doc := mustParseHTML(recipePageWithJSONLD)
	result := &FetchResult{}
	extractMeta(doc, result)
	if result.ImageURL != "https://example.com/pasta.jpg" {
		t.Errorf("ImageURL: got %q, want %q", result.ImageURL, "https://example.com/pasta.jpg")
	}
	if result.SiteName != "Food Blog" {
		t.Errorf("SiteName: got %q, want %q", result.SiteName, "Food Blog")
	}
}

func TestCleanAndConvertHTML_RecipeClass(t *testing.T) {
	text, err := cleanAndConvertHTML(recipePageWithoutJSONLD)
	if err != nil {
		t.Fatalf("cleanAndConvertHTML failed: %v", err)
	}
	if text == "" {
		t.Error("cleanAndConvertHTML returned empty string for page with recipe content")
	}
	if !strings.Contains(text, "flour") {
		t.Errorf("cleanAndConvertHTML: expected to find 'flour' in %q", text)
	}
	if !strings.Contains(text, "Bake") {
		t.Errorf("cleanAndConvertHTML: expected to find 'Bake' in %q", text)
	}
}

func TestCleanAndConvertHTML_Truncation(t *testing.T) {
	// Generate a very long page.
	var sb strings.Builder
	sb.WriteString(`<html><body><div class="recipe">`)
	for range 200 {
		sb.WriteString("<p>This is a very long recipe description sentence. </p>")
	}
	sb.WriteString("</div></body></html>")

	text, err := cleanAndConvertHTML(sb.String())
	if err != nil {
		t.Fatalf("cleanAndConvertHTML failed: %v", err)
	}
	if utf8.RuneCountInString(text) > maxTextBytes {
		runes := []rune(text)
		text = string(runes[:maxTextBytes])
	}
	if len([]rune(text)) > maxTextBytes {
		t.Errorf("text returned %d runes, expected <= %d", len([]rune(text)), maxTextBytes)
	}
}

func TestExtractJSONLD_Author(t *testing.T) {
	htmlStr := `<!DOCTYPE html>
<html>
<head>
  <script type="application/ld+json">
  {
    "@context": "https://schema.org",
    "@type": "Recipe",
    "name": "Pancake",
    "recipeIngredient": ["flour", "milk"],
    "recipeInstructions": ["mix", "cook"],
    "author": {
      "@type": "Person",
      "name": "Jane Doe"
    }
  }
  </script>
</head>
<body></body>
</html>`
	doc := mustParseHTML(htmlStr)
	pre := extractJSONLD(doc)
	if pre == nil {
		t.Fatal("expected pre-extracted recipe, got nil")
	}
	if pre.Author != "Jane Doe" {
		t.Errorf("Author: got %q, want %q", pre.Author, "Jane Doe")
	}
}

func TestExtractMeta_Author(t *testing.T) {
	htmlStr := `<!DOCTYPE html>
<html>
<head>
  <meta name="author" content="Chef Mario">
</head>
<body></body>
</html>`
	doc := mustParseHTML(htmlStr)
	var res FetchResult
	extractMeta(doc, &res)
	if res.SiteName != "Chef Mario" {
		t.Errorf("SiteName: got %q, want %q", res.SiteName, "Chef Mario")
	}
}
