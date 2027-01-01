package main

import (
	"errors"
	"testing"

	"lazynats/internal/app"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFlags(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantVersion bool
		wantErr     bool
		wantPath    string // пусто: ожидаем непустой путь по умолчанию
	}{
		{name: "defaults"},
		{name: "custom config", args: []string{"--config", "/tmp/lazynats.yaml"}, wantPath: "/tmp/lazynats.yaml"},
		{name: "long version flag", args: []string{"--version"}, wantVersion: true},
		{name: "short version flag", args: []string{"-v"}, wantVersion: true},
		{name: "unknown flag", args: []string{"-badflag"}, wantErr: true},
		{name: "help flag", args: []string{"-h"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, showVersion, err := parseFlags(tt.args)

			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantVersion, showVersion)

			if tt.wantPath == "" {
				assert.NotEmpty(t, opts.ConfigPath)
			} else {
				assert.Equal(t, tt.wantPath, opts.ConfigPath)
			}
		})
	}
}

func TestMainExitCode(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		appErr   error
		wantCode int
		wantRun  bool
	}{
		{name: "normal exit", args: []string{"--config", "cfg.yaml"}, wantRun: true},
		{name: "app error", args: []string{"--config", "cfg.yaml"}, appErr: errors.New("boom"), wantCode: 1, wantRun: true},
		{name: "version", args: []string{"--version"}},
		{name: "parse error", args: []string{"-badflag"}, wantCode: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orig := appRun
			t.Cleanup(func() { appRun = orig })

			called := false
			appRun = func(opts app.Options, _ ...tea.ProgramOption) error {
				called = true
				assert.Equal(t, "cfg.yaml", opts.ConfigPath)
				return tt.appErr
			}

			assert.Equal(t, tt.wantCode, run(tt.args))
			assert.Equal(t, tt.wantRun, called)
		})
	}
}
