package fetcher

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"

	"recipe-shelf/internal/model"
)

const maxTextBytes = 4000

type BlogFetcher struct{}

func (f *BlogFetcher) Fetch(ctx context.Context, recipe model.Recipe) (FetchResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, recipe.URL, nil)
	if err != nil {
		return FetchResult{}, fmt.Errorf("blog fetch request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; recipe-shelf/1.0)")
	req.Header.Set("Accept", "text/html")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return FetchResult{}, fmt.Errorf("blog fetch: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return FetchResult{}, fmt.Errorf("blog returned status %d", resp.StatusCode)
	}

	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		return FetchResult{}, fmt.Errorf("unexpected content-type: %s", ct)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // 1 MB limit
	if err != nil {
		return FetchResult{}, fmt.Errorf("blog read body: %w", err)
	}

	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return FetchResult{}, fmt.Errorf("parse html: %w", err)
	}

	result := FetchResult{}

	// Extract og:image and og:site_name from meta tags.
	extractMeta(doc, &result)

	// Try JSON-LD fast path first.
	if pre := extractJSONLD(doc); pre != nil {
		result.PreExtracted = true
		result.ExtractionResult = pre
		return result, nil
	}

	// Fallback: extract relevant text for Gemini.
	result.RawText = extractText(doc)
	return result, nil
}

// extractMeta walks the tree looking for og:image and og:site_name meta tags.
func extractMeta(n *html.Node, result *FetchResult) {
	if n.Type == html.ElementNode && n.Data == "meta" {
		var prop, content string
		for _, a := range n.Attr {
			switch a.Key {
			case "property", "name":
				prop = a.Val
			case "content":
				content = a.Val
			}
		}
		switch prop {
		case "og:image":
			if result.ImageURL == "" {
				result.ImageURL = content
			}
		case "og:site_name":
			if result.SiteName == "" {
				result.SiteName = content
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		extractMeta(c, result)
	}
}

// jsonLDRecipe is the minimal subset of Schema.org Recipe we care about.
type jsonLDRecipe struct {
	Type         interface{} `json:"@type"`
	Name         string      `json:"name"`
	Description  string      `json:"description"`
	Image        interface{} `json:"image"` // can be string or object
	Ingredients  []string    `json:"recipeIngredient"`
	Instructions interface{} `json:"recipeInstructions"` // can be string, []string, or []HowToStep
}

type howToStep struct {
	Type string `json:"@type"`
	Text string `json:"text"`
	Name string `json:"name"`
}

// extractJSONLD scans for <script type="application/ld+json"> blocks and looks
// for a Recipe schema. Returns nil if not found or incomplete.
func extractJSONLD(n *html.Node) *PreExtractedResult {
	if n.Type == html.ElementNode && n.Data == "script" {
		for _, a := range n.Attr {
			if a.Key == "type" && a.Val == "application/ld+json" {
				if n.FirstChild != nil {
					if pre := parseRecipeJSONLD(n.FirstChild.Data); pre != nil {
						return pre
					}
				}
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if pre := extractJSONLD(c); pre != nil {
			return pre
		}
	}
	return nil
}

func parseRecipeJSONLD(raw string) *PreExtractedResult {
	// Handle both a single object and an array of objects (common in blogs).
	raw = strings.TrimSpace(raw)

	// Try array first.
	var arr []json.RawMessage
	if json.Unmarshal([]byte(raw), &arr) == nil {
		for _, item := range arr {
			if pre := tryDecodeRecipe(item); pre != nil {
				return pre
			}
		}
		return nil
	}

	// Try single object.
	var obj json.RawMessage
	if json.Unmarshal([]byte(raw), &obj) == nil {
		return tryDecodeRecipe(obj)
	}
	return nil
}

func tryDecodeRecipe(raw json.RawMessage) *PreExtractedResult {
	var r jsonLDRecipe
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil
	}

	// Determine @type.
	typeName := ""
	switch v := r.Type.(type) {
	case string:
		typeName = v
	case []interface{}:
		for _, t := range v {
			if s, ok := t.(string); ok {
				typeName = s
				break
			}
		}
	}
	if !strings.EqualFold(typeName, "Recipe") {
		return nil
	}

	if len(r.Ingredients) == 0 {
		return nil
	}

	steps := parseInstructions(r.Instructions)
	if len(steps) == 0 {
		return nil
	}

	pre := &PreExtractedResult{
		Title:       r.Name,
		Summary:     r.Description,
		Ingredients: r.Ingredients,
		Steps:       steps,
	}
	return pre
}

func parseInstructions(raw interface{}) []string {
	if raw == nil {
		return nil
	}
	// Re-marshal and try various structures.
	b, _ := json.Marshal(raw)

	// Try []string directly.
	var strs []string
	if json.Unmarshal(b, &strs) == nil && len(strs) > 0 {
		return strs
	}

	// Try single string.
	var s string
	if json.Unmarshal(b, &s) == nil && s != "" {
		return []string{s}
	}

	// Try []HowToStep.
	var steps []howToStep
	if json.Unmarshal(b, &steps) == nil {
		var out []string
		for _, step := range steps {
			text := step.Text
			if text == "" {
				text = step.Name
			}
			if text != "" {
				out = append(out, text)
			}
		}
		return out
	}

	// Try []interface{} with nested HowToSection or HowToStep objects.
	var items []json.RawMessage
	if json.Unmarshal(b, &items) == nil {
		var out []string
		for _, item := range items {
			var step howToStep
			if json.Unmarshal(item, &step) == nil {
				text := step.Text
				if text == "" {
					text = step.Name
				}
				if text != "" {
					out = append(out, text)
				}
			}
		}
		return out
	}

	return nil
}

// extractText walks the HTML tree and collects text from recipe-relevant elements.
func extractText(n *html.Node) string {
	var b strings.Builder
	collectText(n, &b, false)
	text := b.String()
	// Truncate to maxTextBytes (respect UTF-8 boundaries).
	if utf8.RuneCountInString(text) > maxTextBytes {
		runes := []rune(text)
		text = string(runes[:maxTextBytes])
	}
	return strings.TrimSpace(text)
}

// skipTags are elements whose content we skip entirely.
var skipTags = map[string]bool{
	"script": true, "style": true, "nav": true, "footer": true,
	"header": true, "aside": true, "form": true, "button": true,
	"svg": true, "noscript": true, "iframe": true,
}

// recipeKeywords in class/id attributes signal recipe-relevant content.
var recipeKeywords = []string{"recipe", "ingredient", "instruction", "step", "direction", "method"}

func hasRecipeClass(n *html.Node) bool {
	for _, a := range n.Attr {
		if a.Key == "class" || a.Key == "id" {
			lower := strings.ToLower(a.Val)
			for _, kw := range recipeKeywords {
				if strings.Contains(lower, kw) {
					return true
				}
			}
		}
	}
	return false
}

func collectText(n *html.Node, b *strings.Builder, inRecipe bool) {
	if n.Type == html.ElementNode && skipTags[n.Data] {
		return
	}

	if n.Type == html.ElementNode {
		if hasRecipeClass(n) {
			inRecipe = true
		}
	}

	if n.Type == html.TextNode && inRecipe {
		text := strings.TrimSpace(n.Data)
		if text != "" {
			b.WriteString(text)
			b.WriteString(" ")
		}
	}

	// Also capture headings and list items even outside recipe sections,
	// as a broader fallback.
	if n.Type == html.ElementNode && !inRecipe {
		switch n.Data {
		case "h1", "h2", "h3", "li", "p":
			var inner strings.Builder
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				collectText(c, &inner, false)
			}
			text := strings.TrimSpace(inner.String())
			if text != "" {
				b.WriteString(text)
				b.WriteString(" ")
			}
			return
		}
	}

	for c := n.FirstChild; c != nil; c = c.NextSibling {
		collectText(c, b, inRecipe)
	}
}
