package postgrestest

import (
	"strings"
	"testing"
)

func TestDropRefusesOtherDatabases(t *testing.T) {
	for _, name := range []string{"finance", "postgres", "", "my_finance_test_db"} {
		err := drop(t.Context(), name)
		if err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("drop(%q) error = %v, want it to refuse", name, err)
		}
	}
}
