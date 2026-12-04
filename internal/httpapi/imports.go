package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/danbentall04/personal-finance/internal/bankcsv"
	"github.com/danbentall04/personal-finance/internal/civil"
	"github.com/danbentall04/personal-finance/internal/imports"
)

const (
	// maxUploadRequest allows the largest file plus room for the form's other
	// fields and multipart headers. web/src/lib/api-proxy.ts uses the same
	// limit.
	maxUploadRequest = bankcsv.MaxFileBytes + 64<<10
	maxFormValue     = 64
)

type profileJSON struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Version int    `json:"version"`
}

func (a *api) listProfiles(w http.ResponseWriter, _ *http.Request) {
	list := []profileJSON{}
	for _, p := range bankcsv.Profiles() {
		list = append(list, profileJSON{Name: p.Name, Label: p.Label, Version: p.Version})
	}
	writeJSON(w, http.StatusOK, map[string][]profileJSON{"profiles": list})
}

type existingImportJSON struct {
	ID         string     `json:"id"`
	FirstDate  civil.Date `json:"first_date"`
	LastDate   civil.Date `json:"last_date"`
	ImportedAt time.Time  `json:"imported_at"`
}

type previewRowJSON struct {
	Line        int        `json:"line"`
	Date        civil.Date `json:"date"`
	Description string     `json:"description"`
	// Amounts are strings of whole pence. See decision 0002.
	Amount string `json:"amount"`
}

type previewJSON struct {
	PreviewID      string              `json:"preview_id"`
	AccountID      string              `json:"account_id"`
	Profile        string              `json:"profile"`
	ProfileVersion int                 `json:"profile_version"`
	FileHash       string              `json:"file_hash"`
	Status         imports.Status      `json:"status"`
	ExistingImport *existingImportJSON `json:"existing_import"`
	Currency       string              `json:"currency"`
	MoneyIn        string              `json:"money_in"`
	// MoneyOut is negative, like the transactions it adds up.
	MoneyOut     string           `json:"money_out"`
	FirstDate    civil.Date       `json:"first_date"`
	LastDate     civil.Date       `json:"last_date"`
	Transactions []previewRowJSON `json:"transactions"`
}

func toPreviewJSON(p imports.Preview) previewJSON {
	out := previewJSON{
		PreviewID:      p.ID,
		AccountID:      strconv.FormatInt(p.AccountID, 10),
		Profile:        p.Profile,
		ProfileVersion: p.ProfileVersion,
		FileHash:       p.FileHash,
		Status:         p.Status,
		Currency:       "GBP",
		MoneyIn:        strconv.FormatInt(int64(p.MoneyIn), 10),
		MoneyOut:       strconv.FormatInt(int64(p.MoneyOut), 10),
		FirstDate:      p.FirstDate,
		LastDate:       p.LastDate,
		Transactions:   make([]previewRowJSON, 0, len(p.Rows)),
	}
	if e := p.Existing; e != nil {
		out.ExistingImport = &existingImportJSON{
			ID:         strconv.FormatInt(e.ID, 10),
			FirstDate:  e.FirstDate,
			LastDate:   e.LastDate,
			ImportedAt: e.ImportedAt.UTC(),
		}
	}
	for _, row := range p.Rows {
		out.Transactions = append(out.Transactions, previewRowJSON{
			Line:        row.Line,
			Date:        row.Date,
			Description: row.Description,
			Amount:      strconv.FormatInt(int64(row.Amount), 10),
		})
	}
	return out
}

func (a *api) previewImport(w http.ResponseWriter, r *http.Request) {
	upload, ok := readUpload(w, r)
	if !ok {
		return
	}
	accountID, err := strconv.ParseInt(upload.accountID, 10, 64)
	if err != nil || accountID <= 0 {
		writeFieldError(w, "account_id", "Choose an account.")
		return
	}

	preview, err := a.previewer.Preview(r.Context(), accountID, upload.profile, upload.file)
	var invalid *bankcsv.InvalidFileError
	switch {
	case errors.As(err, &invalid):
		writeFileProblems(w, invalid)
	case errors.Is(err, imports.ErrAccountNotFound):
		writeFieldError(w, "account_id", "Choose an account.")
	case errors.Is(err, imports.ErrUnknownProfile):
		writeFieldError(w, "profile", "Choose a bank format.")
	case errors.Is(err, imports.ErrNoTransactions):
		writeFieldError(w, "file", "The file has no transactions.")
	case err != nil:
		a.internalError(w, r, "preview import failed", err)
	default:
		writeJSON(w, http.StatusOK, toPreviewJSON(preview))
	}
}

func writeFileProblems(w http.ResponseWriter, invalid *bankcsv.InvalidFileError) {
	fields := make([]fieldError, 0, len(invalid.Problems))
	for _, p := range invalid.Problems {
		fields = append(fields, fieldError{Line: p.Line, Field: p.Column, Reason: p.Reason})
	}
	writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: errorBody{
		Code:    "invalid_file",
		Message: "The file can't be imported. Fix the problems listed, then try again.",
		Fields:  fields,
		Total:   invalid.Total,
	}})
}

type upload struct {
	accountID string
	profile   string
	file      []byte
}

// readUpload reads a multipart form with account_id, profile and file parts.
// It reads the parts as they arrive, so nothing is written to temporary
// files. The uploaded file's name is never used. If it returns false, it has
// already sent an error response.
func readUpload(w http.ResponseWriter, r *http.Request) (upload, bool) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Upload the file as a form.")
		return upload{}, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadRequest)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_form", "The upload isn't a valid form.")
		return upload{}, false
	}

	var u upload
	seen := map[string]bool{}
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeUploadError(w, err)
			return upload{}, false
		}

		name := part.FormName()
		if seen[name] {
			writeError(w, http.StatusBadRequest, "invalid_form", "The upload has a field more than once.")
			return upload{}, false
		}
		seen[name] = true

		var value []byte
		switch name {
		case "account_id", "profile":
			value, err = readLimited(part, maxFormValue)
		case "file":
			value, err = readLimited(part, bankcsv.MaxFileBytes)
		default:
			writeError(w, http.StatusBadRequest, "invalid_form", "The upload has an unexpected field.")
			return upload{}, false
		}
		if errors.Is(err, errTooLong) && name == "file" {
			writeFieldError(w, "file", "The file is larger than 5 MB.")
			return upload{}, false
		}
		if err != nil {
			writeUploadError(w, err)
			return upload{}, false
		}

		switch name {
		case "account_id":
			u.accountID = string(value)
		case "profile":
			u.profile = string(value)
		case "file":
			u.file = value
		}
	}

	switch {
	case !seen["account_id"]:
		writeFieldError(w, "account_id", "Choose an account.")
	case !seen["profile"]:
		writeFieldError(w, "profile", "Choose a bank format.")
	case !seen["file"] || len(u.file) == 0:
		writeFieldError(w, "file", "Choose a file.")
	default:
		return u, true
	}
	return upload{}, false
}

var errTooLong = errors.New("value too long")

// readLimited reads up to max bytes, returning errTooLong if there's more.
func readLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, errTooLong
	}
	return data, nil
}

func writeUploadError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "The upload is too large.")
		return
	}
	// Don't include the error, which could describe the request.
	writeError(w, http.StatusBadRequest, "invalid_form", "The upload isn't a valid form.")
}
