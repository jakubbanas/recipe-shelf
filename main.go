package main

import (
	"context"
	"embed"
	"log"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpswagger "github.com/swaggo/http-swagger"

	_ "recipe-shelf/docs"
	"recipe-shelf/internal/config"
	"recipe-shelf/internal/db"
	"recipe-shelf/internal/fetcher"
	"recipe-shelf/internal/gemini"
	"recipe-shelf/internal/handler"
	"recipe-shelf/internal/repository"
	"recipe-shelf/internal/worker"
)

//go:embed web
var webFS embed.FS

// @title           Recipe Shelf API
// @version         1.0
// @description     REST API for saving and extracting recipes from URLs.
// @host            localhost:8080
// @BasePath        /api

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	database, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database: %v", err)
	}

	repo := repository.New(database)
	h := handler.New(repo)
	h.SetMediaDir(cfg.MediaDir)

	// Set up HTTP router.
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	r.Route("/api/recipes", func(r chi.Router) {
		r.Get("/", h.List)
		r.Post("/", h.Create)
		r.Post("/upload", h.Upload)
		r.Get("/{id}", h.Get)
		r.Delete("/{id}", h.Delete)
		r.Patch("/{id}/pin", h.TogglePin)
		r.Post("/{id}/retry", h.Retry)
	})
	r.Get("/api/version", h.Version)

	r.Get("/swagger/*", httpswagger.Handler(
		httpswagger.URL("/swagger/doc.json"),
	))

	// Serve locally-stored thumbnails.
	r.Handle("/media/*", http.StripPrefix("/media/", http.FileServer(http.Dir(cfg.MediaDir))))

	// Serve the frontend — catch-all so browser refreshes on /recipes/{id} work.
	r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
		data, err := webFS.ReadFile("web/index.html")
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
	})

	// Start background worker pool.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	f := fetcher.New(cfg.YouTubeAPIKey, cfg.MediaDir)
	e := gemini.New(cfg.GeminiAPIKey)
	pool := worker.New(repo, f, e, cfg.WorkerCount, cfg.MediaDir)
	pool.Start(ctx)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,
	}

	// Run server in a goroutine so we can listen for shutdown.
	go func() {
		log.Printf("listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	// Block until signal received.
	<-ctx.Done()
	log.Println("shutting down…")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*1e9)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("server shutdown: %v", err)
	}
}
