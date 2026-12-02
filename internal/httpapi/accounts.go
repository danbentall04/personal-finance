package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danbentall04/personal-finance/internal/ledger"
	"github.com/danbentall04/personal-finance/internal/postgres"
)

// accountJSON is an account in API responses. JSON tags set the field names.
// IDs are strings, so JavaScript can't lose precision with large values.
type accountJSON struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Currency  string    `json:"currency"`
	CreatedAt time.Time `json:"created_at"`
}

func toAccountJSON(a ledger.Account) accountJSON {
	return accountJSON{
		ID:        strconv.FormatInt(a.ID, 10),
		Name:      a.Name,
		Type:      a.Type,
		Currency:  a.Currency,
		CreatedAt: a.CreatedAt.UTC(),
	}
}

func (a *api) listAccounts(w http.ResponseWriter, r *http.Request) {
	accounts, err := a.ledger.ListAccounts(r.Context())
	if err != nil {
		a.internalError(w, r, "list accounts failed", err)
		return
	}
	list := make([]accountJSON, 0, len(accounts))
	for _, account := range accounts {
		list = append(list, toAccountJSON(account))
	}
	// Wrapping the list in an object lets fields be added later without
	// breaking the frontend.
	writeJSON(w, http.StatusOK, map[string][]accountJSON{"accounts": list})
}

func (a *api) createAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if !readJSON(w, r, &req) {
		return
	}

	account, err := a.ledger.CreateAccount(r.Context(), ledger.NewAccount{Name: req.Name, Type: req.Type})
	var invalid *ledger.ValidationError
	switch {
	case errors.As(err, &invalid):
		writeFieldError(w, invalid.Field, invalid.Reason)
	case err != nil:
		a.internalError(w, r, "create account failed", err)
	default:
		writeJSON(w, http.StatusCreated, toAccountJSON(account))
	}
}

// internalError logs a safe description of err and returns a general error.
func (a *api) internalError(w http.ResponseWriter, r *http.Request, msg string, err error) {
	a.logger.ErrorContext(r.Context(), msg, postgres.ErrorAttr(err))
	writeError(w, http.StatusInternalServerError, "internal_error", "Something went wrong.")
}
