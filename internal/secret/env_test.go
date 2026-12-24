package secret

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestEnvProvider(t *testing.T) {
	p := NewEnvProvider()
	if p.Name() != "env" {
		t.Fatalf("expected provider name 'env', got %q", p.Name())
	}

	ctx := context.Background()
	if err := p.Validate(ctx); err != nil {
		t.Fatalf("expected Validate to succeed, got %v", err)
	}

	// 1. Missing env
	_, err := p.GetSecret(ctx, SecretRef{Item: "NON_EXISTENT_VAR_12345"})
	if err == nil {
		t.Fatalf("expected error for non-existent env var, got nil")
	}

	// 2. Existing env
	t.Setenv("HOP_TEST_SECRET", "superSecretValue")

	val, err := p.GetSecret(ctx, SecretRef{Item: "HOP_TEST_SECRET"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "superSecretValue" {
		t.Fatalf("expected 'superSecretValue', got %q", val)
	}

	// 3. JSON in env
	t.Setenv("HOP_TEST_JSON", `{"username": "jsonUser", "password": "jsonPassword"}`)

	pwd, err := p.GetSecret(ctx, SecretRef{Item: "HOP_TEST_JSON"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pwd != "jsonPassword" {
		t.Fatalf("expected 'jsonPassword', got %q", pwd)
	}

	user, err := p.GetSecret(ctx, SecretRef{Item: "HOP_TEST_JSON", Field: "username"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user != "jsonUser" {
		t.Fatalf("expected 'jsonUser', got %q", user)
	}
}

func TestEnvProvider_DotEnvPrecedenceAndIsolation(t *testing.T) {
	tmpDir := t.TempDir()
	localEnv := filepath.Join(tmpDir, "local.env")
	globalEnv := filepath.Join(tmpDir, "global.env")

	if err := os.WriteFile(localEnv, []byte("SHARED_KEY=from-local\nLOCAL_ONLY='local-val'\n"), 0600); err != nil {
		t.Fatalf("failed to write local.env: %v", err)
	}
	if err := os.WriteFile(globalEnv, []byte("SHARED_KEY=from-global\nGLOBAL_ONLY=\"global-val\"\nOS_OVERRIDDEN=from-global\n"), 0600); err != nil {
		t.Fatalf("failed to write global.env: %v", err)
	}

	t.Setenv("OS_OVERRIDDEN", "from-os")

	p := &EnvProvider{
		dotenvPaths: []string{localEnv, globalEnv},
	}
	ctx := context.Background()

	// 1. Local .env overrides global .env
	got, err := p.GetSecret(ctx, SecretRef{Item: "SHARED_KEY"})
	if err != nil {
		t.Fatalf("unexpected error for SHARED_KEY: %v", err)
	}
	if got != "from-local" {
		t.Errorf("SHARED_KEY = %q, want 'from-local'", got)
	}

	// 2. Global .env supplies keys missing from local .env
	got, err = p.GetSecret(ctx, SecretRef{Item: "GLOBAL_ONLY"})
	if err != nil {
		t.Fatalf("unexpected error for GLOBAL_ONLY: %v", err)
	}
	if got != "global-val" {
		t.Errorf("GLOBAL_ONLY = %q, want 'global-val'", got)
	}

	// 3. Process environment variable overrides .env files
	got, err = p.GetSecret(ctx, SecretRef{Item: "OS_OVERRIDDEN"})
	if err != nil {
		t.Fatalf("unexpected error for OS_OVERRIDDEN: %v", err)
	}
	if got != "from-os" {
		t.Errorf("OS_OVERRIDDEN = %q, want 'from-os'", got)
	}

	// 4. Isolation: .env values must NOT be mutated into os.Environ()
	if leaked := os.Getenv("LOCAL_ONLY"); leaked != "" {
		t.Errorf("LOCAL_ONLY leaked into process env: %q", leaked)
	}
	if leaked := os.Getenv("SHARED_KEY"); leaked != "" {
		t.Errorf("SHARED_KEY leaked into process env: %q", leaked)
	}
	if leaked := os.Getenv("GLOBAL_ONLY"); leaked != "" {
		t.Errorf("GLOBAL_ONLY leaked into process env: %q", leaked)
	}
}

