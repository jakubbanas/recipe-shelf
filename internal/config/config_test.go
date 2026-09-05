package config

import (
	"os"
	"testing"
)

func TestLoad_WithoutGeminiAPIKey(t *testing.T) {
	orig := os.Getenv("GEMINI_API_KEY")
	defer os.Setenv("GEMINI_API_KEY", orig)

	os.Unsetenv("GEMINI_API_KEY")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected Load() to succeed without GEMINI_API_KEY, got err: %v", err)
	}
	if cfg.GeminiAPIKey != "" {
		t.Errorf("expected empty GeminiAPIKey, got %q", cfg.GeminiAPIKey)
	}
}

func TestLoad_WithGeminiAPIKey(t *testing.T) {
	orig := os.Getenv("GEMINI_API_KEY")
	defer os.Setenv("GEMINI_API_KEY", orig)

	os.Setenv("GEMINI_API_KEY", "test-api-key")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected Load() to succeed, got err: %v", err)
	}
	if cfg.GeminiAPIKey != "test-api-key" {
		t.Errorf("expected 'test-api-key', got %q", cfg.GeminiAPIKey)
	}
}
