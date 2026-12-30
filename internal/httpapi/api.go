// Package httpapi handles API routes, request checks and JSON responses.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danbentall04/personal-finance/internal/categories"
	"github.com/danbentall04/personal-finance/internal/imports"
	"github.com/danbentall04/personal-finance/internal/ledger"
	"github.com/danbentall04/personal-finance/internal/postgres"
)

const healthTimeout = 2 * time.Second

// healthChecker is defined here because this package uses it. sqlc's Queries
// type implements it automatically, and tests can use a fake database.
type healthChecker interface {
	HealthCheck(ctx context.Context) (int32, error)
}

// Config contains everything the API needs.
type Config struct {
	// Host is the only accepted Host header, including the port.
	Host string
	// FrontendOrigin is the only Origin allowed to change data.
	FrontendOrigin string
	Logger         *slog.Logger
	Health         healthChecker
	Ledger         *ledger.Ledger
	Importer       *imports.Importer
	Categories     *categories.Categories
}

type api struct {
	logger     *slog.Logger
	health     healthChecker
	ledger     *ledger.Ledger
	importer   *imports.Importer
	categories *categories.Categories
}

// New returns the API's HTTP handler.
func New(cfg Config) http.Handler {
	a := &api{
		logger:     cfg.Logger,
		health:     cfg.Health,
		ledger:     cfg.Ledger,
		importer:   cfg.Importer,
		categories: cfg.Categories,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", a.getHealth)
	mux.HandleFunc("GET /api/accounts", a.listAccounts)
	mux.HandleFunc("POST /api/accounts", a.createAccount)
	mux.HandleFunc("GET /api/import-profiles", a.listProfiles)
	mux.HandleFunc("POST /api/imports/preview", a.previewImport)
	mux.HandleFunc("POST /api/imports", a.confirmImport)
	mux.HandleFunc("GET /api/imports", a.listImports)
	mux.HandleFunc("GET /api/imports/{id}", a.getImport)
	mux.HandleFunc("GET /api/transactions", a.listTransactions)
	mux.HandleFunc("GET /api/transactions/{id}", a.getTransaction)
	mux.HandleFunc("GET /api/categories", a.listCategories)
	mux.HandleFunc("POST /api/categories", a.createCategory)

	return protect(cfg, jsonErrors(mux))
}

// protect adds the checks and logging used for every request. The outermost
// handler runs first, so rejected requests and panics are logged too.
func protect(cfg Config, next http.Handler) http.Handler {
	h := requireOrigin(cfg.FrontendOrigin, next)
	h = requireHost(cfg.Host, h)
	h = recoverPanics(cfg.Logger, h)
	return logRequests(cfg.Logger, h)
}

func (a *api) getHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()

	if _, err := a.health.HealthCheck(ctx); err != nil {
		a.logger.ErrorContext(r.Context(), "health check failed", postgres.ErrorAttr(err))
		writeError(w, http.StatusServiceUnavailable, "database_unavailable", "The database is unavailable.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
