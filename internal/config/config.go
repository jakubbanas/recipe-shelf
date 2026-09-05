package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL  string
	GeminiAPIKey string
	YouTubeAPIKey string
	Port         string
	WorkerCount  int
	MediaDir     string
}

func Load() (*Config, error) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "./recipes.db"
	}

	geminiKey := os.Getenv("GEMINI_API_KEY")
	if geminiKey == "" {
		log.Println("WARNING: GEMINI_API_KEY is not set; Gemini-based recipe extraction will fail until configured")
	}

	youtubeKey := os.Getenv("YOUTUBE_API_KEY")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	workerCount := 3
	if wc := os.Getenv("WORKER_COUNT"); wc != "" {
		n, err := strconv.Atoi(wc)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("WORKER_COUNT must be a positive integer")
		}
		workerCount = n
	}

	mediaDir := os.Getenv("MEDIA_DIR")
	if mediaDir == "" {
		mediaDir = "./media"
	}

	return &Config{
		DatabaseURL:   dbURL,
		GeminiAPIKey:  geminiKey,
		YouTubeAPIKey: youtubeKey,
		Port:          port,
		WorkerCount:   workerCount,
		MediaDir:      mediaDir,
	}, nil
}
