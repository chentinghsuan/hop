package secret

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/thchen1009/hop/internal/config"
)

func defaultDotEnvPaths() []string {
	var paths []string

	// Priority 1 (among .env files): ./.env in the current working directory
	paths = append(paths, ".env")

	// Priority 2: ~/.config/hop/.env (or %APPDATA%\hop\.env)
	if configDir, err := config.GetDefaultConfigDir(); err == nil && configDir != "" {
		paths = append(paths, filepath.Join(configDir, ".env"))
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		paths = append(paths, filepath.Join(home, ".config", "hop", ".env"))
	}

	// Priority 3: OS user config directory for backward compatibility (e.g. ~/Library/Application Support on macOS)
	if osConfigDir, err := os.UserConfigDir(); err == nil && osConfigDir != "" {
		paths = append(paths, filepath.Join(osConfigDir, "hop", ".env"))
	}

	return paths
}

func parseDotEnvFile(filePath string, dst map[string]string) {
	file, err := os.Open(filePath)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			v := strings.TrimSpace(parts[1])
			if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
				v = v[1 : len(v)-1]
			}
			// Keep the first (highest-priority) value encountered for each key.
			if _, exists := dst[k]; !exists && k != "" {
				dst[k] = v
			}
		}
	}
}

// EnvProvider retrieves secrets from local environment variables or .env files.
// Values loaded from .env files are kept in memory rather than calling os.Setenv
// so unrelated secrets are never leaked into child processes.
type EnvProvider struct {
	loadOnce    sync.Once
	dotenvPaths []string
	dotenv      map[string]string
}

// NewEnvProvider creates a new EnvProvider instance.
func NewEnvProvider() *EnvProvider {
	return &EnvProvider{}
}

func (e *EnvProvider) loadDotEnvFiles() {
	e.loadOnce.Do(func() {
		e.dotenv = make(map[string]string)
		paths := e.dotenvPaths
		if paths == nil {
			paths = defaultDotEnvPaths()
		}
		for _, p := range paths {
			parseDotEnvFile(p, e.dotenv)
		}
	})
}

func (e *EnvProvider) Name() string {
	return "env"
}

func (e *EnvProvider) Validate(ctx context.Context) error {
	return nil
}

func (e *EnvProvider) GetSecret(ctx context.Context, ref SecretRef) (string, error) {
	// Explicit process environment variables always take highest precedence.
	val := os.Getenv(ref.Item)
	if val == "" {
		e.loadDotEnvFiles()
		val = e.dotenv[ref.Item]
	}
	if val == "" {
		return "", fmt.Errorf("environment variable %q is empty or not set", ref.Item)
	}
	return extractJSONField(val, ref.Field)
}

