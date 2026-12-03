package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"openlatex/backend/internal/auth"
	"openlatex/backend/internal/compiler"
	"openlatex/backend/internal/config"
	"openlatex/backend/internal/db"
	"openlatex/backend/internal/documents"
	"openlatex/backend/internal/middleware"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("database migration failed: %v", err)
	}

	// Periodically purge expired sessions so the sessions table stays lean.
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < NOW()`)
			}
		}
	}()

	authHandler := auth.NewHandler(pool, cfg.BcryptCost, cfg.SessionTTL, cfg.CookieSecure)
	docHandler := documents.NewHandler(pool, cfg.MaxSourceBytes)
	compileHandler := compiler.NewHandler(pool, cfg.CompilerURL, cfg.MaxConcurrentCompiles, cfg.CompileTimeout, cfg.MaxSourceBytes)

	authLimiter := middleware.NewRateLimiter(20, time.Minute)
	compileLimiter := middleware.NewRateLimiter(60, time.Minute)

	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(chimw.RealIP)
	r.Use(middleware.SecurityHeaders)

	r.Route("/api", func(api chi.Router) {
		api.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		})

		api.Group(func(protected chi.Router) {
			protected.Use(middleware.RequireCSRFHeader)

			// Public auth endpoints (rate-limited)
			protected.Group(func(pub chi.Router) {
				pub.Use(authLimiter.Middleware)
				pub.Post("/auth/register", authHandler.Register)
				pub.Post("/auth/login", authHandler.Login)
			})
			protected.Post("/auth/logout", authHandler.Logout)

			// Authenticated endpoints
			protected.Group(func(authed chi.Router) {
				authed.Use(auth.RequireAuth(pool))

				authed.Get("/auth/me", authHandler.Me)
				authed.Post("/auth/logout-all", authHandler.LogoutAll)
				authed.Get("/auth/sessions", authHandler.ListSessions)
				authed.Delete("/auth/sessions/{id}", authHandler.RevokeSession)

				authed.Get("/documents", docHandler.List)
				authed.Post("/documents", docHandler.Create)
				authed.Get("/documents/{id}", docHandler.Get)
				authed.Put("/documents/{id}", docHandler.Update)
				authed.Delete("/documents/{id}", docHandler.Delete)

				authed.With(compileLimiter.Middleware).Post("/compile", compileHandler.Compile)
				authed.With(compileLimiter.Middleware).Post("/documents/{id}/export", compileHandler.ExportPDF)
			})
		})
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("OpenLaTeX backend listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
