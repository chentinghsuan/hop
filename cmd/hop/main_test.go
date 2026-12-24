package main

import (
	"reflect"
	"testing"
)

func TestRouteArgs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "no arguments routes to interactive connect",
			args: []string{"hop"},
			want: []string{"hop", "connect"},
		},
		{
			name: "tokens route to connect",
			args: []string{"hop", "prod", "mongo", "user"},
			want: []string{"hop", "connect", "prod", "mongo", "user"},
		},
		{
			name: "flat flag only routes to connect",
			args: []string{"hop", "-F"},
			want: []string{"hop", "connect", "-F"},
		},
		{
			name: "config flag before list subcommand preserves list",
			args: []string{"hop", "-c", "/tmp/config.yaml", "list"},
			want: []string{"hop", "-c", "/tmp/config.yaml", "list"},
		},
		{
			name: "long config flag before check subcommand preserves check",
			args: []string{"hop", "--config", "/tmp/config.yaml", "check"},
			want: []string{"hop", "--config", "/tmp/config.yaml", "check"},
		},
		{
			name: "config flag with equals before list subcommand preserves list",
			args: []string{"hop", "--config=/tmp/config.yaml", "list"},
			want: []string{"hop", "--config=/tmp/config.yaml", "list"},
		},
		{
			name: "config flag value named list does not trigger list subcommand",
			args: []string{"hop", "-c", "list"},
			want: []string{"hop", "connect", "-c", "list"},
		},
		{
			name: "config flag before tokens routes to connect",
			args: []string{"hop", "-c", "/tmp/config.yaml", "prod", "mongo"},
			want: []string{"hop", "connect", "-c", "/tmp/config.yaml", "prod", "mongo"},
		},
		{
			name: "short list flag with config flag rewrites to list subcommand",
			args: []string{"hop", "-c", "/tmp/config.yaml", "-l"},
			want: []string{"hop", "list", "-c", "/tmp/config.yaml"},
		},
		{
			name: "list flag before config flag rewrites to list subcommand",
			args: []string{"hop", "--list", "-c", "/tmp/config.yaml"},
			want: []string{"hop", "list", "-c", "/tmp/config.yaml"},
		},
		{
			name: "help flag passes through unchanged",
			args: []string{"hop", "--help"},
			want: []string{"hop", "--help"},
		},
		{
			name: "config flag before help subcommand passes through unchanged",
			args: []string{"hop", "-c", "/tmp/config.yaml", "help"},
			want: []string{"hop", "-c", "/tmp/config.yaml", "help"},
		},
		{
			name: "token named help after another token routes to connect",
			args: []string{"hop", "prod", "help"},
			want: []string{"hop", "connect", "prod", "help"},
		},
		{
			name: "double dash treats subcommand name as connect token",
			args: []string{"hop", "--", "list"},
			want: []string{"hop", "connect", "--", "list"},
		},
		{
			name: "encrypt subcommand passes through unchanged",
			args: []string{"hop", "encrypt", "--key", "projects/p/locations/l/keyRings/r/cryptoKeys/k", "--secret", "pw"},
			want: []string{"hop", "encrypt", "--key", "projects/p/locations/l/keyRings/r/cryptoKeys/k", "--secret", "pw"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := routeArgs(tc.args)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("routeArgs(%v) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}
