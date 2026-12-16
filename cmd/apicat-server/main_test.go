package main

import (
	"os"
	"strings"
	"testing"
)

func TestServerEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("APICAT_LISTEN", "127.0.0.1:9001")
	t.Setenv("APICAT_S3_ENDPOINT", "")

	env, err := loadServerEnv()
	if err != nil {
		t.Fatal(err)
	}
	if got := env.get("APICAT_LISTEN"); got != "127.0.0.1:9001" {
		t.Fatalf("listen without .env = %q", got)
	}

	const file = `# Local settings
APICAT_LISTEN=127.0.0.1:20318
APICAT_S3_ENDPOINT=http://127.0.0.1:19000
APICAT_TEST_DOTENV='literal $value #1'
`
	if err := os.WriteFile(".env", []byte(file), 0600); err != nil {
		t.Fatal(err)
	}
	env, err = loadServerEnv()
	if err != nil {
		t.Fatal(err)
	}
	if got := env.get("APICAT_TEST_DOTENV"); got != "literal $value #1" {
		t.Fatalf("quoted value = %q", got)
	}
	if got := env.get("APICAT_LISTEN"); got != "127.0.0.1:9001" {
		t.Fatalf("environment override = %q", got)
	}
	if got := env.get("APICAT_S3_ENDPOINT"); got != "" {
		t.Fatalf("empty override = %q", got)
	}
}

func TestInvalidServerEnv(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("APICAT_S3_SECRET_KEY='test-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := loadServerEnv()
	if err == nil || !strings.Contains(err.Error(), ".env") || strings.Contains(err.Error(), "test-secret") {
		t.Fatalf("expected a .env error without credentials, got %v", err)
	}
}
