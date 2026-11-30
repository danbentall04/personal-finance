package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoadAPI(t *testing.T) {
	const dbURL = "postgres://finance_app:pw@127.0.0.1:5432/finance"

	tests := []struct {
		name              string
		db, port, origin  string
		wantAddr, wantErr string
	}{
		{name: "defaults", db: dbURL, wantAddr: "127.0.0.1:8080"},
		{name: "custom port", db: dbURL, port: "9000", wantAddr: "127.0.0.1:9000"},
		{name: "missing database URL", wantErr: "DATABASE_URL"},
		{name: "port includes a host", db: dbURL, port: "0.0.0.0:8080", wantErr: "API_PORT"},
		{name: "port too large", db: dbURL, port: "65536", wantErr: "API_PORT"},
		{name: "port with leading zero", db: dbURL, port: "08080", wantErr: "API_PORT"},
		{name: "origin with trailing slash", db: dbURL, origin: "http://127.0.0.1:3000/", wantErr: "FRONTEND_ORIGIN"},
		{name: "origin on another host", db: dbURL, origin: "http://example.com", wantErr: "FRONTEND_ORIGIN"},
		{name: "wildcard origin", db: dbURL, origin: "*", wantErr: "FRONTEND_ORIGIN"},
		{name: "origin with username", db: dbURL, origin: "http://user@127.0.0.1:3000", wantErr: "FRONTEND_ORIGIN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.Setenv restores each variable after the test.
			t.Setenv("DATABASE_URL", tt.db)
			t.Setenv("API_PORT", tt.port)
			t.Setenv("FRONTEND_ORIGIN", tt.origin)

			got, err := LoadAPI()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want one mentioning %s", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Addr != tt.wantAddr {
				t.Errorf("Addr = %q, want %q", got.Addr, tt.wantAddr)
			}
		})
	}
}

func TestLoadDotEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := LoadDotEnv(); err != nil {
		t.Fatalf("missing .env: %v", err)
	}

	t.Setenv("FINANCE_TEST_EXISTING", "from environment")
	t.Setenv("FINANCE_TEST_NEW", "")
	os.Unsetenv("FINANCE_TEST_NEW") // t.Setenv still restores it afterwards.

	content := "FINANCE_TEST_EXISTING=file\nFINANCE_TEST_PASSWORD=pw\nFINANCE_TEST_NEW=user:${FINANCE_TEST_PASSWORD}\n"
	t.Setenv("FINANCE_TEST_PASSWORD", "")
	os.Unsetenv("FINANCE_TEST_PASSWORD")
	if err := os.WriteFile(".env", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LoadDotEnv(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("FINANCE_TEST_EXISTING"); got != "from environment" {
		t.Errorf("existing variable was replaced with %q", got)
	}
	// .env.example relies on this to build the database URLs.
	if got := os.Getenv("FINANCE_TEST_NEW"); got != "user:pw" {
		t.Errorf("new variable = %q, want the password filled in", got)
	}
}

func TestLoadDotEnvHidesContents(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("SECRET-PASSWORD without equals\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := LoadDotEnv()
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "SECRET") {
		t.Errorf("error includes .env contents: %v", err)
	}
}
