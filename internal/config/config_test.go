package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestResolveTargetsSimplified(t *testing.T) {
	yamlData := `
version: "1"
default_secret_provider: bitwarden

environments:
  prod:
    name: "Production"
    mongo:
      user:
        description: "User Cluster"
        host: "user-mongo.company.internal"
        port: 27017
        user: "admin"
        secret:
          item: "prod-mongo-user"
      analytics:
        host: "analytics.mongodb.net"
        srv: true
        user: "dw"
        secret:
          provider: 1password
          item: "op://analytics/pwd"
    mysql:
      order:
        host: "order-db.internal"
        port: 3306
        user: "order_app"
        database: "order_prod"
        secret:
          item: "prod-mysql-order"
`

	var cfg Config
	if err := yaml.Unmarshal([]byte(yamlData), &cfg); err != nil {
		t.Fatalf("failed to unmarshal yaml: %v", err)
	}

	targets, err := cfg.ResolveTargets()
	if err != nil {
		t.Fatalf("unexpected error resolving targets: %v", err)
	}

	if len(targets) != 3 {
		t.Fatalf("expected 3 targets, got %d", len(targets))
	}

	var userMongo, analyticsMongo, orderMySQL *ResolvedTarget
	for i := range targets {
		tgt := &targets[i]
		if tgt.ServiceType == "mongo" && tgt.InstanceKey == "user" {
			userMongo = tgt
		}
		if tgt.ServiceType == "mongo" && tgt.InstanceKey == "analytics" {
			analyticsMongo = tgt
		}
		if tgt.ServiceType == "mysql" && tgt.InstanceKey == "order" {
			orderMySQL = tgt
		}
	}

	if userMongo == nil || analyticsMongo == nil || orderMySQL == nil {
		t.Fatalf("missing target in resolved list")
	}

	// Verify userMongo
	if host, _ := userMongo.Properties["host"].(string); host != "user-mongo.company.internal" {
		t.Errorf("expected host 'user-mongo.company.internal', got %q", host)
	}
	if userMongo.Secret.Item != "prod-mongo-user" {
		t.Errorf("expected secret item 'prod-mongo-user', got %q", userMongo.Secret.Item)
	}
	if userMongo.Secret.Provider != "bitwarden" {
		t.Errorf("expected secret provider 'bitwarden', got %q", userMongo.Secret.Provider)
	}

	// Verify analyticsMongo
	if srv, _ := analyticsMongo.Properties["srv"].(bool); !srv {
		t.Errorf("expected srv to be true")
	}
	if analyticsMongo.Secret.Provider != "1password" {
		t.Errorf("expected secret provider '1password', got %q", analyticsMongo.Secret.Provider)
	}
	if analyticsMongo.Secret.Item != "op://analytics/pwd" {
		t.Errorf("expected secret item 'op://analytics/pwd', got %q", analyticsMongo.Secret.Item)
	}

	// Verify orderMySQL
	if db, _ := orderMySQL.Properties["database"].(string); db != "order_prod" {
		t.Errorf("expected db 'order_prod', got %q", db)
	}
}

func TestResolveTargets_DeterministicAndDeepMerge(t *testing.T) {
	rawYAML := `
version: "1.0"
default_secret_provider: bitwarden
environments:
  stage:
    name: Staging
    mysql:
      defaults:
        host: 127.0.0.1
        port: 3306
        secret:
          provider: gcp_kms
          key: "projects/my-prj/locations/global/keyRings/ring/cryptoKeys/db-key"
      b_order:
        database: order_db
        secret:
          ciphertext: "CIPHER_ORDER"
      a_user:
        database: user_db
        secret:
          ciphertext: "CIPHER_USER"
  prod:
    name: Production
    mongo:
      user:
        uri: "mongodb://localhost:27017"
        secret:
          provider: gcp
          item: "prod-mongo-user"
`
	var cfg Config
	if err := yaml.Unmarshal([]byte(rawYAML), &cfg); err != nil {
		t.Fatalf("failed to unmarshal config: %v", err)
	}

	targets, err := cfg.ResolveTargets()
	if err != nil {
		t.Fatalf("ResolveTargets failed: %v", err)
	}

	if len(targets) != 3 {
		t.Fatalf("expected 3 targets, got %d", len(targets))
	}

	// 1. Verify document preservation order: stage/b_order -> stage/a_user -> prod/user
	if targets[0].EnvKey != "stage" || targets[0].InstanceKey != "b_order" {
		t.Errorf("expected first target to be stage/b_order (file order), got %s/%s", targets[0].EnvKey, targets[0].InstanceKey)
	}
	if targets[1].EnvKey != "stage" || targets[1].InstanceKey != "a_user" {
		t.Errorf("expected second target to be stage/a_user (file order), got %s/%s", targets[1].EnvKey, targets[1].InstanceKey)
	}
	if targets[2].EnvKey != "prod" || targets[2].InstanceKey != "user" {
		t.Errorf("expected third target to be prod/user (file order), got %s/%s", targets[2].EnvKey, targets[2].InstanceKey)
	}

	// 2. Verify deep merge of defaults.secret with instance secret
	kmsTarget := targets[1]
	if kmsTarget.Secret.Provider != "gcp_kms" {
		t.Errorf("expected inherited provider 'gcp_kms', got %q", kmsTarget.Secret.Provider)
	}
	if kmsTarget.Secret.Key != "projects/my-prj/locations/global/keyRings/ring/cryptoKeys/db-key" {
		t.Errorf("expected inherited KMS key, got %q", kmsTarget.Secret.Key)
	}
	if kmsTarget.Secret.Ciphertext != "CIPHER_USER" {
		t.Errorf("expected instance ciphertext 'CIPHER_USER', got %q", kmsTarget.Secret.Ciphertext)
	}
	if !kmsTarget.Secret.HasSecret() {
		t.Errorf("expected HasSecret() to be true for KMS target")
	}
	if got := kmsTarget.Secret.Summary(); got != "gcp_kms (key:db-key)" {
		t.Errorf("expected Summary() 'gcp_kms (key:db-key)', got %q", got)
	}

	// 3. Verify empty default Field so plain secrets in GCP/KMS work without JSON parsing errors
	if kmsTarget.Secret.Field != "" {
		t.Errorf("expected empty default Field, got %q", kmsTarget.Secret.Field)
	}
}

func TestGetDefaultConfigPath(t *testing.T) {
	dir, err := GetDefaultConfigDir()
	if err != nil {
		t.Fatalf("unexpected error getting default config dir: %v", err)
	}
	path, err := GetDefaultConfigPath()
	if err != nil {
		t.Fatalf("unexpected error getting default config path: %v", err)
	}

	expectedPath := filepath.Join(dir, ConfigFileName)
	if path != expectedPath {
		t.Errorf("expected path %q, got %q", expectedPath, path)
	}

	if runtime.GOOS != "windows" {
		home, err := os.UserHomeDir()
		if err == nil && os.Getenv("XDG_CONFIG_HOME") == "" {
			expectedDir := filepath.Join(home, ".config", ConfigDirName)
			if dir != expectedDir {
				t.Errorf("expected unix config dir %q, got %q", expectedDir, dir)
			}
		}
	}
}

func TestFindConfigFile_CustomAndDefault(t *testing.T) {
	// Non-existent custom path should error
	_, err := FindConfigFile("/path/to/non/existent/hop/config.yaml")
	if err == nil {
		t.Errorf("expected error for non-existent custom path")
	}

	// Test finding a temporary config file
	tmpDir := t.TempDir()
	tmpConfig := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(tmpConfig, []byte("version: \"1.0\"\n"), 0600); err != nil {
		t.Fatalf("failed to write tmp config: %v", err)
	}

	found, err := FindConfigFile(tmpConfig)
	if err != nil {
		t.Fatalf("failed to find custom config: %v", err)
	}
	if found != tmpConfig {
		t.Errorf("expected %q, got %q", tmpConfig, found)
	}

	// Test finding via HOP_CONFIG env var
	t.Setenv(EnvConfigVar, tmpConfig)
	foundEnv, err := FindConfigFile("")
	if err != nil {
		t.Fatalf("failed to find config via env: %v", err)
	}
	if foundEnv != tmpConfig {
		t.Errorf("expected %q via env, got %q", tmpConfig, foundEnv)
	}
}

func TestResolveTargets_DecodeErrors(t *testing.T) {
	t.Run("malformed defaults returns error", func(t *testing.T) {
		rawYAML := `
version: "1"
environments:
  prod:
    mysql:
      defaults: "not-a-map"
      user:
        host: "db.internal"
`
		var cfg Config
		if err := yaml.Unmarshal([]byte(rawYAML), &cfg); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}
		_, err := cfg.ResolveTargets()
		if err == nil {
			t.Fatalf("expected error for malformed defaults, got nil")
		}
		if !strings.Contains(err.Error(), "defaults") || !strings.Contains(err.Error(), "prod.mysql") {
			t.Errorf("unexpected error message: %v", err)
		}
	})

	t.Run("malformed instance target returns error", func(t *testing.T) {
		rawYAML := `
version: "1"
environments:
  prod:
    mongo:
      user:
        - "unexpected-sequence"
`
		var cfg Config
		if err := yaml.Unmarshal([]byte(rawYAML), &cfg); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}
		_, err := cfg.ResolveTargets()
		if err == nil {
			t.Fatalf("expected error for malformed target, got nil")
		}
		if !strings.Contains(err.Error(), "prod.mongo.user") {
			t.Errorf("unexpected error message: %v", err)
		}
	})

	t.Run("empty null defaults and target remain valid", func(t *testing.T) {
		rawYAML := `
version: "1"
environments:
  prod:
    mongo:
      defaults:
      user:
`
		var cfg Config
		if err := yaml.Unmarshal([]byte(rawYAML), &cfg); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}
		targets, err := cfg.ResolveTargets()
		if err != nil {
			t.Fatalf("expected null defaults/target to succeed, got: %v", err)
		}
		if len(targets) != 1 || targets[0].InstanceKey != "user" {
			t.Errorf("unexpected targets: %+v", targets)
		}
	})
}
