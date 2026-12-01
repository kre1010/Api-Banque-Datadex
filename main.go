package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"api-banque-datadex/internal/favorites"
	"api-banque-datadex/internal/handlers"
	"api-banque-datadex/internal/plaid"
)

func getEnvOrDefault(key, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}

func resolveDir(dirName string) string {
	if info, err := os.Stat(dirName); err == nil && info.IsDir() {
		abs, err := filepath.Abs(dirName)
		if err == nil {
			return abs
		}
		return dirName
	}

	exePath, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exePath)
		candidate := filepath.Join(exeDir, dirName)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}

	return dirName
}

func withStaticHeaders(next http.Handler, devMode bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if devMode {
			w.Header().Set("Cache-Control", "no-store, must-revalidate")
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	port := getEnvOrDefault("PORT", "8080")
	institutionID := getEnvOrDefault("PLAID_INSTITUTION_ID", "ins_109508")
	startDate := getEnvOrDefault("PLAID_START_DATE", "2026-01-01")
	endDate := getEnvOrDefault("PLAID_END_DATE", "2026-11-24")
	devMode := getEnvOrDefault("DEV_MODE", "true") == "true"

	staticDir := resolveDir("static")
	templatesDir := resolveDir("templates")
	dataDir := resolveDir("data")

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatalf("Erreur création dossier data : %v", err)
	}

	if _, err := os.Stat(filepath.Join(staticDir, "style.css")); err != nil {
		log.Printf("Attention : %s introuvable (%v)", filepath.Join(staticDir, "style.css"), err)
	}

	favStore, err := favorites.NewStore(filepath.Join(dataDir, "favorites.json"))
	if err != nil {
		log.Fatalf("Erreur initialisation favoris : %v", err)
	}

	plaidClient, err := plaid.NewClient()
	if err != nil {
		log.Printf("Attention client Plaid : %v", err)
	}

	app := &handlers.AppHandler{
		PlaidClient:   plaidClient,
		FavStore:      favStore,
		TemplatesDir:  templatesDir,
		InstitutionID: institutionID,
		StartDate:     startDate,
		EndDate:       endDate,
	}

	mux := http.NewServeMux()

	fileServer := http.FileServer(http.Dir(staticDir))
	mux.Handle("/static/", http.StripPrefix("/static/", withStaticHeaders(fileServer, devMode)))

	mux.HandleFunc("/", app.Home)
	mux.HandleFunc("/transactions", app.Transactions)
	mux.HandleFunc("/transactions/", app.TransactionDetail)
	mux.HandleFunc("/favorites", app.Favorites)
	mux.HandleFunc("/about", app.About)

	mux.HandleFunc("/favorites/add", app.AddFavorite)
	mux.HandleFunc("/favorites/remove", app.RemoveFavorite)

	addr := ":" + port
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErrCh := make(chan error, 1)
	go func() {
		log.Printf("Serveur FDN Private Banking démarré sur http://localhost%s (static=%s)", addr, staticDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrCh <- err
		}
		close(serverErrCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrCh:
		if err != nil {
			log.Fatalf("Erreur serveur : %v", err)
		}
	case sig := <-sigCh:
		log.Printf("Signal reçu (%v), arrêt propre du serveur...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Fatalf("Erreur arrêt serveur : %v", err)
		}
	}
}