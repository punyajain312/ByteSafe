// Package server wires configuration, storage, repositories, services and
// handlers into one http.Handler. main() and the tests both build the app
// through New, so the tests exercise exactly what runs in production.
package server

import (
	"database/sql"
	"net/http"

	"balkanid-capstone/internal/auth"
	"balkanid-capstone/internal/config"
	"balkanid-capstone/internal/handlers"
	"balkanid-capstone/internal/middleware"
	"balkanid-capstone/internal/repo"
	"balkanid-capstone/internal/services"
	"balkanid-capstone/internal/storage"

	"github.com/rs/cors"
)

func New(cfg config.Config, database *sql.DB) (http.Handler, error) {
	store, err := storage.NewLocal(cfg.UploadDir)
	if err != nil {
		return nil, err
	}
	tokens := auth.NewTokenManager(cfg.JWTSecret)

	userRepo := repo.NewUserRepo(database)
	authService := services.NewAuthService(userRepo, tokens)
	if cfg.AdminEmail != "" && cfg.AdminPassword != "" {
		if err := authService.EnsureAdmin(cfg.AdminEmail, cfg.AdminPassword); err != nil {
			return nil, err
		}
	}

	fileService := services.NewFileService(repo.NewFileRepo(database), store)
	shareService := services.NewShareService(repo.NewShareRepo(database), store)
	uploadService := services.NewUploadService(repo.NewUploadRepo(database), store)
	searchService := services.NewSearchService(repo.NewSearchRepo(database))
	suggestService := services.NewSuggestionService(repo.NewSuggestionRepo(database))
	adminService := services.NewAdminDashService(repo.NewAdminDashRepo(database))
	partialService := services.NewPartialPublicService(repo.NewPartialPublicRepo(database), userRepo)

	authH := handlers.NewAuthHandler(authService)
	fileH := handlers.NewFileHandler(fileService)
	shareH := handlers.NewShareHandler(fileService, shareService, cfg.PublicBaseURL)
	uploadH := handlers.NewUploadHandler(uploadService, cfg.MaxUploadBytes)
	searchH := handlers.NewSearchHandler(searchService)
	suggestH := handlers.NewSuggestionHandler(suggestService)
	adminH := handlers.NewAdminDashHandler(adminService)
	partialH := handlers.NewPartialPublicHandler(partialService)
	statsH := handlers.NewStatsHandler(database)

	requireAuth := middleware.NewAuth(tokens)
	user := func(h http.HandlerFunc) http.Handler { return requireAuth(h) }
	admin := func(h http.HandlerFunc) http.Handler { return requireAuth(middleware.AdminOnly(h)) }

	// Method-aware patterns (Go 1.22+): a request with the wrong method gets
	// 405 from the router instead of reaching a handler.
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := database.PingContext(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})

	// Public: no login
	mux.HandleFunc("POST /signup", authH.Signup)
	mux.HandleFunc("POST /login", authH.Login)
	mux.HandleFunc("POST /admin/login", authH.AdminLogin)
	mux.HandleFunc("GET /public/list", shareH.ListShares)
	mux.HandleFunc("GET /public/file", shareH.AccessShare)
	mux.HandleFunc("GET /public/download", shareH.Download)

	// Logged-in users
	mux.Handle("GET /files", user(fileH.ListFiles))
	mux.Handle("GET /files/download", user(fileH.Download))
	mux.Handle("POST /files/bulk", user(fileH.BulkAction))
	mux.Handle("POST /files/visibility", user(fileH.UpdateVisibility))
	mux.Handle("POST /upload", user(uploadH.UploadFile))
	mux.Handle("DELETE /delete", user(fileH.DeleteFile))
	mux.Handle("POST /search", user(searchH.SearchFiles))
	mux.Handle("GET /suggest/files", user(suggestH.SuggestFilenames))
	mux.Handle("GET /suggest/uploaders", user(suggestH.SuggestUploaders))
	mux.Handle("GET /stats", user(statsH.GetStats))

	mux.Handle("POST /share", user(shareH.CreateShare))
	mux.Handle("POST /unshare", user(shareH.UnshareFile))
	mux.Handle("POST /share/user", user(partialH.ShareFile))
	mux.Handle("POST /partial-public/share", user(partialH.ShareFile))
	mux.Handle("DELETE /partial-public/unshare", user(partialH.UnshareFile))
	mux.Handle("GET /partial-public/file", user(partialH.GetFileShares))
	mux.Handle("GET /partial-public/user", user(partialH.GetFilesForUser))

	// Admins only
	mux.Handle("GET /admin/users", admin(adminH.ListUsers))
	mux.Handle("GET /admin/files", admin(adminH.ListAllFiles))
	mux.Handle("GET /admin/stats", admin(adminH.SystemStats))

	// CORS runs outside the router, so browser preflight (OPTIONS) requests
	// are answered here and never need a token.
	return cors.New(cors.Options{
		AllowedOrigins: cfg.AllowedOrigins,
		AllowedMethods: []string{"GET", "POST", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Authorization", "Content-Type"},
	}).Handler(mux), nil
}
