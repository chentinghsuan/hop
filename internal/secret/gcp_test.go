package secret

import (
	"errors"
	"testing"
)

func TestExtractJSONField(t *testing.T) {
	jsonData := `{"username": "dbuser", "password": "superSecretPassword123", "port": 3306}`

	// 1. Extract password field
	val, err := extractJSONField(jsonData, "password")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "superSecretPassword123" {
		t.Fatalf("expected 'superSecretPassword123', got %q", val)
	}

	// 2. Extract username field
	val, err = extractJSONField(jsonData, "username")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "dbuser" {
		t.Fatalf("expected 'dbuser', got %q", val)
	}

	// 3. Extract non-existent field
	_, err = extractJSONField(jsonData, "non_existent")
	if err == nil {
		t.Fatalf("expected error for non-existent field, got nil")
	}

	// 4. Empty field on plain text returns raw
	val, err = extractJSONField("raw-text-secret", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "raw-text-secret" {
		t.Fatalf("expected 'raw-text-secret', got %q", val)
	}

	// 5. Empty field on JSON automatically defaults to "password"
	val, err = extractJSONField(jsonData, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "superSecretPassword123" {
		t.Fatalf("expected 'superSecretPassword123' when field is empty on JSON, got %q", val)
	}
}

func TestBuildSecretResourceName(t *testing.T) {
	tests := []struct {
		name     string
		item     string
		version  string
		project  string
		envVars  map[string]string
		expected string
		wantErr  error
	}{
		{
			name:     "Simple secret name with project",
			item:     "my-db-pass",
			version:  "latest",
			project:  "my-prj",
			expected: "projects/my-prj/secrets/my-db-pass/versions/latest",
		},
		{
			name:     "Already full resource name without version",
			item:     "projects/my-prj/secrets/my-db-pass",
			version:  "2",
			project:  "",
			expected: "projects/my-prj/secrets/my-db-pass/versions/2",
		},
		{
			name:     "Already full resource name with version",
			item:     "projects/my-prj/secrets/my-db-pass/versions/3",
			version:  "latest",
			project:  "",
			expected: "projects/my-prj/secrets/my-db-pass/versions/3",
		},
		{
			name:     "Falls back to GOOGLE_CLOUD_PROJECT when project omitted",
			item:     "my-db-pass",
			version:  "latest",
			project:  "",
			envVars:  map[string]string{"GOOGLE_CLOUD_PROJECT": "env-prj"},
			expected: "projects/env-prj/secrets/my-db-pass/versions/latest",
		},
		{
			name:     "Falls back to CLOUDSDK_CORE_PROJECT when project omitted",
			item:     "my-db-pass",
			version:  "latest",
			project:  "",
			envVars:  map[string]string{"CLOUDSDK_CORE_PROJECT": "sdk-core-prj"},
			expected: "projects/sdk-core-prj/secrets/my-db-pass/versions/latest",
		},
		{
			name:    "Errors instead of building projects/default when project is missing",
			item:    "my-db-pass",
			version: "latest",
			project: "",
			wantErr: errMissingGCPProject,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GOOGLE_CLOUD_PROJECT", "")
			t.Setenv("GCLOUD_PROJECT", "")
			t.Setenv("CLOUDSDK_CORE_PROJECT", "")
			for k, v := range tt.envVars {
				t.Setenv(k, v)
			}

			res, err := buildSecretResourceName(tt.item, tt.version, tt.project)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("buildSecretResourceName() err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("buildSecretResourceName() unexpected error: %v", err)
			}
			if res != tt.expected {
				t.Fatalf("buildSecretResourceName() = %q, expected %q", res, tt.expected)
			}
		})
	}
}

