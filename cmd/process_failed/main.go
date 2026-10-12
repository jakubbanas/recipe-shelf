package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"recipe-shelf/internal/db"
	"recipe-shelf/internal/fetcher"
	"recipe-shelf/internal/gemini"
	"recipe-shelf/internal/repository"
	"recipe-shelf/internal/worker"
)

func main() {
	dbPath := flag.String("db", envOrDefault("DATABASE_URL", "./recipes.db"), "Path to SQLite database")
	geminiKey := flag.String("gemini-key", os.Getenv("GEMINI_API_KEY"), "Google Gemini API key")
	youtubeKey := flag.String("youtube-key", os.Getenv("YOUTUBE_API_KEY"), "YouTube API key (optional)")
	mediaDir := flag.String("media-dir", envOrDefault("MEDIA_DIR", "./media"), "Directory for thumbnail storage")
	requeueOnly := flag.Bool("requeue-only", false, "Only reset failed recipes to 'queued' status without running extraction")
	flag.Parse()

	log.Printf("Connecting to database: %s", *dbPath)
	database, err := db.Open(*dbPath)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer database.Close()

	repo := repository.New(database)

	if *requeueOnly {
		count, err := repo.RequeueFailed()
		if err != nil {
			log.Fatalf("failed to requeue failed recipes: %v", err)
		}
		log.Printf("Requeued %d failed recipe(s) to 'queued' status.", count)
		return
	}

	recipes, err := repo.FindFailed()
	if err != nil {
		log.Fatalf("failed to query failed recipes: %v", err)
	}

	if len(recipes) == 0 {
		log.Println("No failed recipes found in database.")
		return
	}

	if *geminiKey == "" {
		log.Fatalf("GEMINI_API_KEY is required to process recipes. Set the GEMINI_API_KEY environment variable or pass -gemini-key (or use -requeue-only to just reset their status).")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	f := fetcher.New(*youtubeKey, *mediaDir)
	e := gemini.New(*geminiKey)
	pool := worker.New(repo, f, e, 1, *mediaDir)

	total := len(recipes)
	log.Printf("Found %d failed recipe(s). Starting processing...\n", total)

	var succeeded, failed int
	for i, rec := range recipes {
		select {
		case <-ctx.Done():
			log.Println("Process interrupted by user.")
			printSummary(total, succeeded, failed)
			return
		default:
		}

		fmt.Printf("\n[%d/%d] Processing recipe %s\n  URL: %s\n  Source: %s\n",
			i+1, total, rec.ID, rec.URL, rec.SourceType)

		if err := pool.ProcessRecipe(ctx, rec); err != nil {
			failed++
			fmt.Printf("  -> [FAILED] %v\n", err)
		} else {
			succeeded++
			// Fetch updated to show title if available
			if updated, err := repo.FindByID(rec.ID); err == nil && updated.Title.Valid {
				fmt.Printf("  -> [OK] %s\n", updated.Title.String)
			} else {
				fmt.Printf("  -> [OK] Extracted successfully\n")
			}
		}
	}

	printSummary(total, succeeded, failed)
}

func printSummary(total, succeeded, failed int) {
	fmt.Printf("\n========================================\n")
	fmt.Printf("Summary: %d total | %d succeeded | %d failed\n", total, succeeded, failed)
	fmt.Printf("========================================\n")
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
