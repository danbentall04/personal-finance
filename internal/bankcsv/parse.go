package bankcsv

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/danbentall04/personal-finance/internal/civil"
	"github.com/danbentall04/personal-finance/internal/money"
)

// Limits agreed in the Phase 1 plan (choice G).
const (
	MaxFileBytes = 5 << 20 // 5 MB
	MaxRows      = 10_000  // Data rows, not counting the header
	// MaxProblems is how many problems are returned. Total still counts all
	// of them.
	MaxProblems = 100
)

// Statement dates outside this range are almost certainly a format mistake.
var (
	earliestDate, _ = civil.New(1990, 1, 1)
	latestDate, _   = civil.New(2099, 12, 31)
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// File is a valid statement file.
type File struct {
	Profile        string
	ProfileVersion int
	// Header is the stored header, without excluded columns.
	Header []string
	Rows   []Row
}

// Row is one transaction from the file.
type Row struct {
	// Line is the line where the row starts in the file. The header is
	// line 1, unless the file starts with blank lines.
	Line int
	// Cells are the stored values, in the same order as File.Header. They're
	// exactly as parsed, except that Go's CSV reader changes CRLF to LF
	// inside quoted values.
	Cells []string

	Date        civil.Date
	Description string // Cell value with spaces trimmed from both ends
	Amount      money.Pence
}

// Problem explains why part of a file is invalid. It never includes values
// from the file, so it's safe to log and show to the user.
type Problem struct {
	// Line is the line in the file, or 0 for problems with the whole file.
	Line int
	// Column is a column name from the profile, or "" if the problem isn't
	// about one column.
	Column string
	Reason string
}

// InvalidFileError is returned when a file can't be imported. Problems holds
// up to MaxProblems problems, in the order found.
type InvalidFileError struct {
	Problems []Problem
	Total    int
}

func (e *InvalidFileError) Error() string {
	return fmt.Sprintf("invalid statement file: %d problems", e.Total)
}

// problems collects problems up to the limit, but counts them all.
type problems struct {
	list  []Problem
	total int
}

func (p *problems) add(line int, column, reason string) {
	p.total++
	if len(p.list) < MaxProblems {
		p.list = append(p.list, Problem{Line: line, Column: column, Reason: reason})
	}
}

func (p *problems) err() error {
	if p.total == 0 {
		return nil
	}
	return &InvalidFileError{Problems: p.list, Total: p.total}
}

// Parse checks a whole statement file against a profile. If anything is
// invalid, it returns an *InvalidFileError and no rows, so a file is either
// imported completely or not at all.
func Parse(data []byte, profile Profile) (*File, error) {
	var found problems

	if len(data) > MaxFileBytes {
		found.add(0, "", fmt.Sprintf("The file is larger than %d MB.", MaxFileBytes>>20))
		return nil, found.err()
	}
	data = bytes.TrimPrefix(data, utf8BOM)
	if !utf8.Valid(data) {
		found.add(lineOf(data, firstInvalidUTF8(data)), "", "The file must be UTF-8 text.")
		return nil, found.err()
	}
	// PostgreSQL text can't store NUL characters.
	if i := bytes.IndexByte(data, 0); i >= 0 {
		found.add(lineOf(data, i), "", "The file contains a NUL character, which isn't allowed.")
		return nil, found.err()
	}

	r := csv.NewReader(bytes.NewReader(data))
	// Every row must have the same number of columns as the header.
	r.FieldsPerRecord = len(profile.Header)
	// The defaults are already strict, but set them here so they're clear:
	// quotes must be used correctly, and spaces are kept.
	r.LazyQuotes = false
	r.TrimLeadingSpace = false

	header, err := r.Read()
	if errors.Is(err, io.EOF) {
		found.add(0, "", "The file is empty.")
		return nil, found.err()
	}
	if err != nil && !errors.Is(err, csv.ErrFieldCount) {
		addCSVError(&found, err)
		return nil, found.err()
	}
	if !slices.Equal(header, profile.Header) {
		line, _ := r.FieldPos(0)
		found.add(line, "", fmt.Sprintf("The column headings don't match the %s format.", profile.Name))
		return nil, found.err()
	}

	cols := columns{
		date:        profile.column(profile.DateColumn),
		description: profile.column(profile.DescriptionColumn),
		amount:      profile.column(profile.AmountColumn),
	}
	file := &File{Profile: profile.Name, ProfileVersion: profile.Version, Header: profile.StoredHeader()}

	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			addCSVError(&found, err)
			// A wrong number of columns only affects this row. Other errors,
			// such as broken quotes, make later row boundaries unreliable.
			if errors.Is(err, csv.ErrFieldCount) {
				continue
			}
			break
		}
		if len(file.Rows)+1 > MaxRows {
			found.add(0, "", fmt.Sprintf("The file has more than %d rows.", MaxRows))
			break
		}

		line, _ := r.FieldPos(0)
		row, ok := parseRow(&found, profile, cols, line, record)
		if ok {
			file.Rows = append(file.Rows, row)
		}
	}

	if err := found.err(); err != nil {
		return nil, err
	}
	return file, nil
}

type columns struct {
	date, description, amount int
}

// parseRow checks one row. It reports every problem in the row, not just the
// first.
func parseRow(found *problems, p Profile, cols columns, line int, record []string) (Row, bool) {
	before := found.total
	row := Row{Line: line, Cells: p.keep(record)}

	date, err := civil.Parse(p.DateLayout, record[cols.date])
	switch {
	case err != nil:
		found.add(line, p.DateColumn, "Enter a real date in the profile's format.")
	case date.Before(earliestDate) || date.After(latestDate):
		found.add(line, p.DateColumn, "The date must be between 1990 and 2099.")
	default:
		row.Date = date
	}

	row.Description = strings.TrimSpace(record[cols.description])
	if row.Description == "" {
		found.add(line, p.DescriptionColumn, "The description is empty.")
	}

	amount, err := money.ParseDecimal(record[cols.amount])
	switch {
	case errors.Is(err, money.ErrOutOfRange):
		found.add(line, p.AmountColumn, "The amount is too large.")
	case err != nil:
		found.add(line, p.AmountColumn, "The amount must look like -12.50 or 1,234.56.")
	case amount == 0:
		found.add(line, p.AmountColumn, "The amount can't be zero.")
	default:
		row.Amount = amount
	}

	return row, found.total == before
}

// addCSVError adds a problem for an error from the CSV reader. The reader's
// own message isn't used, so no values from the file are included.
func addCSVError(found *problems, err error) {
	var parseErr *csv.ParseError
	if !errors.As(err, &parseErr) {
		found.add(0, "", "The file couldn't be read as CSV.")
		return
	}
	switch {
	case errors.Is(err, csv.ErrFieldCount):
		found.add(parseErr.StartLine, "", "The row has the wrong number of columns.")
	case errors.Is(err, csv.ErrQuote), errors.Is(err, csv.ErrBareQuote):
		found.add(parseErr.Line, "", "The row has a quote in the wrong place. Rows after this one weren't checked.")
	default:
		found.add(parseErr.Line, "", "The row couldn't be read as CSV. Rows after this one weren't checked.")
	}
}

// lineOf returns the line number of a byte position.
func lineOf(data []byte, i int) int {
	return bytes.Count(data[:i], []byte{'\n'}) + 1
}

func firstInvalidUTF8(data []byte) int {
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && size == 1 {
			return i
		}
		i += size
	}
	return len(data)
}
