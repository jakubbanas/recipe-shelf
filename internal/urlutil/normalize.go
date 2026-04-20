package urlutil

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"recipe-shelf/internal/model"
)

// trackingParams is the set of query parameter keys to strip during normalization.
var trackingParams = map[string]struct{}{
	"fbclid": {}, "gclid": {}, "msclkid": {}, "ttclid": {}, "igshid": {},
	"ref": {}, "referrer": {}, "source": {},
	"_ga": {}, "_gl": {}, "_hsenc": {}, "_hsmi": {},
	"mc_cid": {}, "mc_eid": {},
}

// Normalize parses rawURL, strips tracking parameters and fragments, and returns
// a canonical URL string suitable for duplicate detection.
func Normalize(rawURL string) (string, error) {
	// Prepend scheme if missing so url.Parse handles it correctly.
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("URL scheme must be http or https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return "", fmt.Errorf("URL has no host")
	}

	// Lowercase the host.
	u.Host = strings.ToLower(u.Host)

	// Remove fragment.
	u.Fragment = ""

	// Strip tracking query parameters.
	q := u.Query()
	for key := range q {
		lower := strings.ToLower(key)
		if _, bad := trackingParams[lower]; bad || strings.HasPrefix(lower, "utm_") {
			delete(q, key)
		}
	}

	// Re-encode with sorted keys for deterministic output.
	if len(q) > 0 {
		keys := make([]string, 0, len(q))
		for k := range q {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			for _, v := range q[k] {
				parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(v))
			}
		}
		u.RawQuery = strings.Join(parts, "&")
	} else {
		u.RawQuery = ""
	}

	// Strip trailing slash from non-root paths.
	if u.Path != "/" && strings.HasSuffix(u.Path, "/") {
		u.Path = strings.TrimRight(u.Path, "/")
	}

	return u.String(), nil
}

// DetectSource returns the SourceType based on the URL's host.
func DetectSource(rawURL string) model.SourceType {
	u, err := url.Parse(rawURL)
	if err != nil {
		return model.SourceBlog
	}
	host := strings.ToLower(u.Host)
	host = strings.TrimPrefix(host, "www.")
	switch host {
	case "instagram.com":
		return model.SourceInstagram
	case "youtube.com", "youtu.be", "m.youtube.com":
		return model.SourceYouTube
	case "facebook.com", "fb.com", "fb.watch", "m.facebook.com":
		return model.SourceFacebook
	}
	return model.SourceBlog
}
