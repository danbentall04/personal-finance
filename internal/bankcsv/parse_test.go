package bankcsv

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/danbentall04/personal-finance/internal/money"
)

const header = "Date,Description,Amount,Balance,Account Number\n"

func readFixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "synthetic", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// parseInvalid parses data and returns the problems, failing if it's valid.
func parseInvalid(t *testing.T, data []byte) *InvalidFileError {
	t.Helper()
	file, err := Parse(data, Synthetic)
	var invalid *InvalidFileError
	if !errors.As(err, &invalid) {
		t.Fatalf("Parse() = %v, %v; want an InvalidFileError", file, err)
	}
	if file != nil {
		t.Error("Parse() returned rows with an error")
	}
	return invalid
}

type wantRow struct {
	line        int
	date        string
	description string
	amount      money.Pence
	cells       []string
}

func checkRows(t *testing.T, got []Row, want []wantRow) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d rows, want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.Line != w.line || g.Date.String() != w.date || g.Description != w.description || g.Amount != w.amount {
			t.Errorf("row %d = line %d, %s, %q, %s; want line %d, %s, %q, %s",
				i, g.Line, g.Date, g.Description, g.Amount, w.line, w.date, w.description, w.amount)
		}
		if !slices.Equal(g.Cells, w.cells) {
			t.Errorf("row %d cells = %q, want %q", i, g.Cells, w.cells)
		}
	}
}

func TestParseValid(t *testing.T) {
	file, err := Parse(readFixture(t, "valid.csv"), Synthetic)
	if err != nil {
		t.Fatal(err)
	}
	if file.Profile != "synthetic" || file.ProfileVersion != 1 {
		t.Errorf("profile = %s %d", file.Profile, file.ProfileVersion)
	}
	// Account Number is never returned.
	if want := []string{"Date", "Description", "Amount", "Balance"}; !slices.Equal(file.Header, want) {
		t.Errorf("header = %q, want %q", file.Header, want)
	}
	checkRows(t, file.Rows, []wantRow{
		{2, "2026-01-05", "EXAMPLE EMPLOYER", 250000, []string{"05/01/2026", "EXAMPLE EMPLOYER", "2500.00", "3000.00"}},
		{3, "2026-01-06", "EXAMPLE SHOP, TOWN", -1250, []string{"06/01/2026", "EXAMPLE SHOP, TOWN", "-12.50", "2987.50"}},
		// Both identical café purchases are kept.
		{4, "2026-01-06", "EXAMPLE CAFE", -300, []string{"06/01/2026", "EXAMPLE CAFE", "-3.00", "2984.50"}},
		{5, "2026-01-06", "EXAMPLE CAFE", -300, []string{"06/01/2026", "EXAMPLE CAFE", "-3.00", "2981.50"}},
	})
}

// A file saved on Windows: a byte order mark, CRLF line endings, a blank line,
// a line break inside quotes and thousands separators.
func TestParseWindowsFile(t *testing.T) {
	file, err := Parse(readFixture(t, "windows.csv"), Synthetic)
	if err != nil {
		t.Fatal(err)
	}
	checkRows(t, file.Rows, []wantRow{
		// The row starts on line 2, and its quoted line break ends on line 3.
		// Go's CSV reader changes the CRLF inside the quotes to LF.
		{2, "2026-01-07", "EXAMPLE RENT\nJANUARY", -125000, []string{"07/01/2026", "EXAMPLE RENT\nJANUARY", "-1,250.00", "1731.50"}},
		// Line 4 is blank. The description is trimmed, but the saved cell
		// keeps its spaces.
		{5, "2026-01-08", "EXAMPLE REFUND", 123456, []string{"08/01/2026", "  EXAMPLE REFUND  ", "1,234.56", "2966.06"}},
	})
}

func TestParseHeaderOnly(t *testing.T) {
	file, err := Parse(readFixture(t, "header-only.csv"), Synthetic)
	if err != nil || len(file.Rows) != 0 {
		t.Fatalf("Parse() = %+v, %v; want no rows and no error", file, err)
	}
}

func TestParseRowProblems(t *testing.T) {
	invalid := parseInvalid(t, readFixture(t, "row-problems.csv"))
	want := []Problem{
		{2, "Date", "Enter a real date in the profile's format."},
		{3, "Description", "The description is empty."},
		{3, "Amount", "The amount must look like -12.50 or 1,234.56."},
		{5, "", "The row has the wrong number of columns."},
		{6, "Amount", "The amount can't be zero."},
	}
	if !slices.Equal(invalid.Problems, want) || invalid.Total != len(want) {
		t.Errorf("problems = %+v (total %d)\nwant %+v", invalid.Problems, invalid.Total, want)
	}
}

func TestParseStopsAtBrokenQuote(t *testing.T) {
	invalid := parseInvalid(t, readFixture(t, "broken-quote.csv"))
	// Line 4 has an invalid amount, but it isn't checked because the broken
	// quote on line 3 means the rows after it can't be trusted.
	if invalid.Total != 1 || invalid.Problems[0].Line != 3 || !strings.Contains(invalid.Problems[0].Reason, "quote") {
		t.Errorf("problems = %+v, want one quote problem on line 3", invalid.Problems)
	}
}

func TestParseFileProblems(t *testing.T) {
	tests := []struct {
		name   string
		data   []byte
		line   int
		reason string
	}{
		{"empty", []byte{}, 0, "empty"},
		{"only a byte order mark", utf8BOM, 0, "empty"},
		{"wrong header", readFixture(t, "wrong-header.csv"), 1, "column headings"},
		{"header in a different order", []byte("Description,Date,Amount,Balance,Account Number\n"), 1, "column headings"},
		{"header with extra spaces", []byte("Date, Description,Amount,Balance,Account Number\n"), 1, "column headings"},
		{"header with too few columns", []byte("Date,Description,Amount\n"), 1, "column headings"},
		{"Windows-1252 text", []byte(header + "05/01/2026,CAF\xc9,-3.00,0.00,0\n"), 2, "UTF-8"},
		{"NUL character", []byte(header + "05/01/2026,EXAMPLE\x00,-3.00,0.00,0\n"), 2, "NUL"},
		{"too large", bytes.Repeat([]byte("a"), MaxFileBytes+1), 0, "larger than 5 MB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			invalid := parseInvalid(t, tt.data)
			p := invalid.Problems[0]
			if invalid.Total != 1 || p.Line != tt.line || !strings.Contains(p.Reason, tt.reason) {
				t.Errorf("problems = %+v, want one on line %d mentioning %q", invalid.Problems, tt.line, tt.reason)
			}
		})
	}
}

func TestParseRowValues(t *testing.T) {
	tests := []struct {
		name, row, column string
	}{
		{"date before 1990", "31/12/1989,EXAMPLE,-1.00,0,0", "Date"},
		{"date after 2099", "01/01/2100,EXAMPLE,-1.00,0,0", "Date"},
		{"US date order", "01/31/2026,EXAMPLE,-1.00,0,0", "Date"},
		{"ISO date", "2026-01-05,EXAMPLE,-1.00,0,0", "Date"},
		{"description of spaces", "05/01/2026,   ,-1.00,0,0", "Description"},
		{"amount with pound sign", "05/01/2026,EXAMPLE,£1.00,0,0", "Amount"},
		{"amount too large", "05/01/2026,EXAMPLE,92233720368547758.08,0,0", "Amount"},
		{"negative zero", "05/01/2026,EXAMPLE,-0.00,0,0", "Amount"},
		{"too many columns", "05/01/2026,EXAMPLE,-1.00,0,0,extra", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			invalid := parseInvalid(t, []byte(header+tt.row+"\n"))
			if invalid.Total != 1 || invalid.Problems[0].Line != 2 || invalid.Problems[0].Column != tt.column {
				t.Errorf("problems = %+v, want one for %q on line 2", invalid.Problems, tt.column)
			}
		})
	}
}

// Balance isn't used, so it isn't checked.
func TestParseIgnoresBalanceFormat(t *testing.T) {
	file, err := Parse([]byte(header+"05/01/2026,EXAMPLE,-1.00,,0\n"), Synthetic)
	if err != nil || len(file.Rows) != 1 {
		t.Fatalf("Parse() = %+v, %v", file, err)
	}
}

func TestParseProblemsHideValues(t *testing.T) {
	rows := []string{
		"PRIVATE1,EXAMPLE,-1.00,0,0",
		"05/01/2026,EXAMPLE,PRIVATE2,0,0",
		"05/01/2026,EXAMPLE,-1.00,0,0,PRIVATE3",
		`05/01/2026,"PRIVATE4"x,-1.00,0,0`,
	}
	invalid := parseInvalid(t, []byte(header+strings.Join(rows, "\n")+"\n"))
	if got := fmt.Sprintf("%+v %v", invalid.Problems, invalid); strings.Contains(got, "PRIVATE") {
		t.Errorf("problems include a value from the file: %s", got)
	}
}

func TestParseLimits(t *testing.T) {
	row := "05/01/2026,EXAMPLE,-1.00,0,0\n"

	t.Run("maximum rows", func(t *testing.T) {
		file, err := Parse([]byte(header+strings.Repeat(row, MaxRows)), Synthetic)
		if err != nil || len(file.Rows) != MaxRows {
			t.Fatalf("got %v; want %d rows", err, MaxRows)
		}
	})

	t.Run("one row too many", func(t *testing.T) {
		invalid := parseInvalid(t, []byte(header+strings.Repeat(row, MaxRows+1)))
		if invalid.Total != 1 || !strings.Contains(invalid.Problems[0].Reason, "more than 10000 rows") {
			t.Errorf("problems = %+v", invalid.Problems)
		}
	})

	t.Run("problems are capped but counted", func(t *testing.T) {
		bad := "05/01/2026,EXAMPLE,bad,0,0\n"
		invalid := parseInvalid(t, []byte(header+strings.Repeat(bad, MaxProblems+50)))
		if len(invalid.Problems) != MaxProblems || invalid.Total != MaxProblems+50 {
			t.Errorf("got %d problems, total %d; want %d, total %d", len(invalid.Problems), invalid.Total, MaxProblems, MaxProblems+50)
		}
	})
}

// Changing the returned cells must not change the profile or other rows.
func TestRowsDontShareCells(t *testing.T) {
	file, err := Parse(readFixture(t, "valid.csv"), Synthetic)
	if err != nil {
		t.Fatal(err)
	}
	file.Header[0] = "changed"
	file.Rows[0].Cells[0] = "changed"
	if Synthetic.Header[0] != "Date" || file.Rows[1].Cells[0] == "changed" {
		t.Error("returned slices share memory with the profile or other rows")
	}
}

func TestLookupProfile(t *testing.T) {
	if p, ok := LookupProfile("synthetic"); !ok || p.Name != "synthetic" {
		t.Errorf("LookupProfile(synthetic) = %v, %t", p.Name, ok)
	}
	for _, name := range []string{"", "Synthetic", "unknown"} {
		if _, ok := LookupProfile(name); ok {
			t.Errorf("LookupProfile(%q) found a profile", name)
		}
	}
	Profiles()[0].Name = "changed"
	if _, ok := LookupProfile("synthetic"); !ok {
		t.Error("changing the result of Profiles() changed the list")
	}
}

func TestProfilesAreValid(t *testing.T) {
	names := map[string]bool{}
	for _, p := range Profiles() {
		if p.Name == "" || p.Label == "" || p.Version < 1 {
			t.Errorf("%s: missing name, label or version", p.Name)
		}
		if names[p.Name] {
			t.Errorf("duplicate profile name %q", p.Name)
		}
		names[p.Name] = true
		seen := map[string]bool{}
		for _, h := range p.Header {
			if seen[h] {
				t.Errorf("%s: duplicate column %q", p.Name, h)
			}
			seen[h] = true
		}
		for _, col := range append([]string{p.DateColumn, p.DescriptionColumn, p.AmountColumn}, p.Excluded...) {
			if !seen[col] {
				t.Errorf("%s: column %q isn't in the header", p.Name, col)
			}
		}
		for _, col := range []string{p.DateColumn, p.DescriptionColumn, p.AmountColumn} {
			if slices.Contains(p.Excluded, col) {
				t.Errorf("%s: column %q is used but excluded", p.Name, col)
			}
		}
	}
}

// FuzzParse checks that Parse never crashes and that its results always follow
// the rules. To search for new failures, run:
//
//	go test ./internal/bankcsv -fuzz FuzzParse -fuzztime 60s
func FuzzParse(f *testing.F) {
	for _, name := range []string{"valid.csv", "windows.csv", "row-problems.csv", "broken-quote.csv", "wrong-header.csv", "header-only.csv"} {
		f.Add(readFixture(f, name))
	}
	f.Add([]byte(header + "05/01/2026,\"A\"\"B\",-1.00,0,0\n"))

	stored := Synthetic.StoredHeader()
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := Parse(data, Synthetic)
		if err != nil {
			var invalid *InvalidFileError
			if !errors.As(err, &invalid) || file != nil {
				t.Fatalf("unexpected result: %v, %v", file, err)
			}
			if len(invalid.Problems) == 0 || len(invalid.Problems) > MaxProblems || invalid.Total < len(invalid.Problems) {
				t.Fatalf("problems = %d, total %d", len(invalid.Problems), invalid.Total)
			}
			for _, p := range invalid.Problems {
				if p.Line < 0 || (p.Column != "" && !slices.Contains(stored, p.Column)) || p.Reason == "" {
					t.Fatalf("invalid problem %+v", p)
				}
			}
			return
		}

		if !slices.Equal(file.Header, stored) || len(file.Rows) > MaxRows {
			t.Fatalf("header %q, %d rows", file.Header, len(file.Rows))
		}
		lastLine := 0
		for _, row := range file.Rows {
			if row.Line <= lastLine || len(row.Cells) != len(stored) || row.Date.IsZero() ||
				strings.TrimSpace(row.Description) != row.Description || row.Description == "" || row.Amount == 0 {
				t.Fatalf("invalid row %+v after line %d", row, lastLine)
			}
			lastLine = row.Line
		}
	})
}
