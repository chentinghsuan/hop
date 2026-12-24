package connector

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/thchen1009/hop/internal/config"
	"github.com/thchen1009/hop/internal/secret"
)

func TestBuildMongoURI(t *testing.T) {
	t.Run("spaces and special characters round-trip via userinfo percent encoding", func(t *testing.T) {
		user := "my user:1"
		pass := "p@ss word/with?chars#and%20+plus"
		uri := buildMongoURI(map[string]any{
			"host":        "mongo.internal",
			"port":        27017,
			"database":    "appdb",
			"auth_source": "admin",
		}, user, pass)

		if strings.Contains(uri, "p%40ss+word") {
			t.Fatalf("password space must be percent-encoded as %%20, not '+': %s", uri)
		}

		parsed, err := url.Parse(uri)
		if err != nil {
			t.Fatalf("failed to parse generated URI %q: %v", uri, err)
		}
		if parsed.User == nil {
			t.Fatalf("expected userinfo in URI %q", uri)
		}
		if gotUser := parsed.User.Username(); gotUser != user {
			t.Errorf("decoded username = %q, want %q", gotUser, user)
		}
		gotPass, ok := parsed.User.Password()
		if !ok || gotPass != pass {
			t.Errorf("decoded password = %q (ok=%v), want %q", gotPass, ok, pass)
		}
		if parsed.Query().Get("authSource") != "admin" {
			t.Errorf("authSource = %q, want 'admin'", parsed.Query().Get("authSource"))
		}
	})

	t.Run("custom URI template encodes spaces as %20", func(t *testing.T) {
		user := "atlas user"
		pass := "sec ret@123"
		uri := buildMongoURI(map[string]any{
			"uri": "mongodb+srv://{{USER}}:{{PASSWORD}}@cluster0.mongodb.net/prod",
		}, user, pass)

		parsed, err := url.Parse(uri)
		if err != nil {
			t.Fatalf("failed to parse template URI %q: %v", uri, err)
		}
		if parsed.User.Username() != user {
			t.Errorf("decoded username = %q, want %q", parsed.User.Username(), user)
		}
		gotPass, _ := parsed.User.Password()
		if gotPass != pass {
			t.Errorf("decoded password = %q, want %q", gotPass, pass)
		}
	})

	t.Run("SRV URI omits port", func(t *testing.T) {
		uri := buildMongoURI(map[string]any{
			"host":     "analytics.mongodb.net",
			"srv":      true,
			"database": "dw",
		}, "reader", "")
		if uri != "mongodb+srv://reader@analytics.mongodb.net/dw" {
			t.Errorf("unexpected SRV URI: %q", uri)
		}
	})
}

func TestMaskMongoURI(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "URI with username and password",
			input:    "mongodb://admin:superSecret123@localhost:27017/my_db?authSource=admin",
			expected: "mongodb://admin:******@localhost:27017/my_db?authSource=admin",
		},
		{
			name:     "URI with username only",
			input:    "mongodb://admin@localhost:27017/my_db",
			expected: "mongodb://admin@localhost:27017/my_db",
		},
		{
			name:     "URI without credentials",
			input:    "mongodb://localhost:27017/my_db",
			expected: "mongodb://localhost:27017/my_db",
		},
		{
			name:     "Invalid URI format returns original",
			input:    "://invalid-uri",
			expected: "://invalid-uri",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			masked := maskMongoURI(tt.input)
			if masked != tt.expected {
				t.Errorf("maskMongoURI(%q) = %q, expected %q", tt.input, masked, tt.expected)
			}
		})
	}
}

func TestMongoConnectorMetadata(t *testing.T) {
	c := NewMongoConnector()
	if c.Type() != "mongo" {
		t.Errorf("expected type 'mongo', got %q", c.Type())
	}
	aliases := c.Aliases()
	foundAtlas := false
	for _, a := range aliases {
		if a == "atlas" {
			foundAtlas = true
			break
		}
	}
	if !foundAtlas {
		t.Errorf("expected alias 'atlas' in MongoConnector aliases")
	}
}

type mockKMSProvider struct{}

func (m *mockKMSProvider) Name() string                      { return "gcp_kms" }
func (m *mockKMSProvider) Validate(ctx context.Context) error { return nil }
func (m *mockKMSProvider) GetSecret(ctx context.Context, ref secret.SecretRef) (string, error) {
	if ref.Field == "username" {
		return "kms_admin", nil
	}
	return "kms_decrypted_pwd", nil
}

func TestResolveCredentials_KMSAndGetStringSlice(t *testing.T) {
	resolver := secret.NewResolver(&mockKMSProvider{})
	target := config.ResolvedTarget{
		Properties: map[string]any{
			"extra_args": []any{"--tls", "--quiet"},
		},
		Secret: config.SecretConfig{
			Provider:   "gcp_kms",
			Key:        "projects/p/locations/l/keyRings/r/cryptoKeys/k",
			Ciphertext: "BASE64_CIPHER",
			Field:      "password",
		},
	}

	user, pwd, err := ResolveCredentials(context.Background(), "Mongo", target, resolver, "default_user")
	if err != nil {
		t.Fatalf("ResolveCredentials failed: %v", err)
	}
	if pwd != "kms_decrypted_pwd" {
		t.Errorf("expected password 'kms_decrypted_pwd', got %q", pwd)
	}
	if user != "kms_admin" {
		t.Errorf("expected auto-resolved username 'kms_admin', got %q", user)
	}

	extra := GetStringSlice(target.Properties, "extra_args")
	if len(extra) != 2 || extra[0] != "--tls" || extra[1] != "--quiet" {
		t.Errorf("unexpected extra_args: %v", extra)
	}
}


