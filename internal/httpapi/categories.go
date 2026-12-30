package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danbentall04/personal-finance/internal/categories"
)

// categoryJSON is a category in API responses.
type categoryJSON struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"created_at"`
}

func toCategoryJSON(c categories.Category) categoryJSON {
	return categoryJSON{
		ID:        strconv.FormatInt(c.ID, 10),
		Name:      c.Name,
		Kind:      c.Kind,
		CreatedAt: c.CreatedAt.UTC(),
	}
}

func (a *api) listCategories(w http.ResponseWriter, r *http.Request) {
	list, err := a.categories.List(r.Context())
	if err != nil {
		a.internalError(w, r, "list categories failed", err)
		return
	}
	out := make([]categoryJSON, 0, len(list))
	for _, c := range list {
		out = append(out, toCategoryJSON(c))
	}
	writeJSON(w, http.StatusOK, map[string][]categoryJSON{"categories": out})
}

func (a *api) createCategory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	if !readJSON(w, r, &req) {
		return
	}

	category, err := a.categories.Create(r.Context(), categories.NewCategory{Name: req.Name, Kind: req.Kind})
	var invalid *categories.ValidationError
	switch {
	case errors.As(err, &invalid):
		writeFieldError(w, invalid.Field, invalid.Reason)
	case errors.Is(err, categories.ErrDuplicateName):
		// The field lets the form show the problem next to the name.
		writeJSON(w, http.StatusConflict, errorResponse{Error: errorBody{
			Code:    "category_exists",
			Message: "A category with this name already exists.",
			Fields:  []fieldError{{Field: "name", Reason: "A category with this name already exists."}},
		}})
	case err != nil:
		a.internalError(w, r, "create category failed", err)
	default:
		writeJSON(w, http.StatusCreated, toCategoryJSON(category))
	}
}
