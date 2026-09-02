package fetcher

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	md "github.com/JohannesKaufmann/html-to-markdown"
	"github.com/PuerkitoBio/goquery"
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

	// Extract og:image, og:site_name, and author from meta tags.
	extractMeta(doc, &result)

	// Try JSON-LD fast path first.
	if pre := extractJSONLD(doc); pre != nil {
		result.PreExtracted = true
		result.ExtractionResult = pre
		if result.SiteName == "" && pre.Author != "" {
			result.SiteName = pre.Author
		}
		if result.SiteName == "" {
			if u, err := url.Parse(recipe.URL); err == nil {
				result.SiteName = strings.TrimPrefix(u.Hostname(), "www.")
			}
		}
		return result, nil
	}

	// Fallback: extract relevant text for Gemini.
	markdown, err := cleanAndConvertHTML(string(body))
	if err != nil {
		return FetchResult{}, fmt.Errorf("clean and convert HTML: %w", err)
	}
	if utf8.RuneCountInString(markdown) > maxTextBytes {
		runes := []rune(markdown)
		markdown = string(runes[:maxTextBytes])
	}
	result.RawText = strings.TrimSpace(markdown)

	if result.SiteName == "" {
		if u, err := url.Parse(recipe.URL); err == nil {
			result.SiteName = strings.TrimPrefix(u.Hostname(), "www.")
		}
	}

	return result, nil
}

// extractMeta walks the tree looking for og:image, og:site_name, and author meta tags.
func extractMeta(n *html.Node, result *FetchResult) {
	if n.Type == html.ElementNode && n.Data == "meta" {
		var prop, content string
		for _, a := range n.Attr {
			switch strings.ToLower(a.Key) {
			case "property", "name":
				prop = strings.ToLower(a.Val)
			case "content":
				content = strings.TrimSpace(a.Val)
			}
		}
		switch prop {
		case "og:image":
			if result.ImageURL == "" {
				result.ImageURL = content
			}
		case "og:site_name":
			if result.SiteName == "" && content != "" {
				result.SiteName = content
			}
		case "author", "article:author", "twitter:creator":
			if result.SiteName == "" && content != "" {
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
	Author       interface{} `json:"author"`
	Publisher    interface{} `json:"publisher"`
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

	author := parseAuthorOrPublisher(r.Author)
	if author == "" {
		author = parseAuthorOrPublisher(r.Publisher)
	}

	pre := &PreExtractedResult{
		Title:       r.Name,
		Summary:     r.Description,
		Ingredients: r.Ingredients,
		Steps:       steps,
		Author:      author,
	}
	return pre
}

func parseAuthorOrPublisher(raw interface{}) string {
	if raw == nil {
		return ""
	}
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v)
	case map[string]interface{}:
		if name, ok := v["name"].(string); ok {
			return strings.TrimSpace(name)
		}
	case []interface{}:
		for _, item := range v {
			if s := parseAuthorOrPublisher(item); s != "" {
				return s
			}
		}
	}
	return ""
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

func cleanAndConvertHTML(htmlStr string) (string, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlStr))
	if err != nil {
		return "", err
	}

	// Remove noise
	doc.Find("script, style, nav, footer, header, img, noscript, iframe").Remove()

	// Isolate core content
	var content *goquery.Selection
	if main := doc.Find("main"); main.Length() > 0 {
		content = main
	} else if divContent := doc.Find("#content"); divContent.Length() > 0 {
		content = divContent
	} else {
		content = doc.Find("body")
	}

	// Replace links with their text
	content.Find("a").Each(func(i int, s *goquery.Selection) {
		s.ReplaceWithHtml(s.Text())
	})

	isolatedHTML, err := content.Html()
	if err != nil {
		return "", err
	}

	converter := md.NewConverter("", true, nil)
	markdown, err := converter.ConvertString(isolatedHTML)
	if err != nil {
		return "", err
	}

	// Strip excessive newlines
	re := regexp.MustCompile(`\n{3,}`)
	markdown = re.ReplaceAllString(markdown, "\n\n")

	return markdown, nil
}
