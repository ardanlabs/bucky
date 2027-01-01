package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ardanlabs/bucky/pkg/download"
	"github.com/urfave/cli/v2"
)

func TestInstallExistingLibrary(t *testing.T) {
	other := "linux"
	if runtime.GOOS == other {
		other = "darwin"
	}
	digest := strings.Repeat("a", 64)
	host := &download.InstallRecord{OS: runtime.GOOS, Processor: "cpu", Tag: "v1.9.6", ManifestSHA256: digest}
	foreign := &download.InstallRecord{OS: other, Processor: "cpu", Tag: "v1.9.6"}

	tests := []struct {
		name    string
		library string
		record  *download.InstallRecord
		args    []string
		wantErr error
	}{
		{"manual install", host.OS, nil, nil, nil},
		{"manual with explicit OS", host.OS, nil, []string{"-os", host.OS}, download.ErrNoInstallRecord},
		{"manual foreign install", other, nil, []string{"-os", other, "-p", "cpu"}, download.ErrNoInstallRecord},
		{"processor", host.OS, host, []string{"-p", "vulkan"}, download.ErrRecordMismatch},
		{"OS", host.OS, host, []string{"-os", other}, download.ErrRecordMismatch},
		{"missing target library", host.OS, foreign, []string{"-os", other}, download.ErrRecordMismatch},
		{"foreign install", other, foreign, nil, download.ErrRecordMismatch},
		{"matching foreign install", other, foreign, []string{"-os", other}, nil},
		{"version", host.OS, host, []string{"-v", "v1.9.5"}, download.ErrRecordMismatch},
		{"pin", host.OS, host, []string{"-v", "v1.9.6@sha256:" + strings.Repeat("b", 64)}, download.ErrRecordMismatch},
		{"matching flags", host.OS, host, []string{"-p", "cpu", "-os", host.OS, "-v", "v1.9.6@sha256:" + strings.ToUpper(digest)}, nil},
		{"CUDA alias", "linux", &download.InstallRecord{OS: "linux", Processor: "cuda"}, []string{"-os", "linux", "-p", "cuda12"}, nil},
		{"Metal alias", "darwin", &download.InstallRecord{OS: "darwin", Processor: "metal"}, []string{"-os", "darwin", "-p", "cpu"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, download.LibraryName(tt.library)), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if tt.record != nil {
				if err := download.WriteInstallRecord(dir, *tt.record); err != nil {
					t.Fatal(err)
				}
			}
			app := cli.App{Commands: []*cli.Command{InstallCmd}}
			err := app.Run(append([]string{"bucky", "install", "-lib", dir}, tt.args...))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("install: got %v, want %v", err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), "--upgrade") {
				t.Errorf("install: got %v, want --upgrade guidance", err)
			}
		})
	}
}

func TestCUDAProcessor(t *testing.T) {
	tests := []struct {
		os      string
		version string
		want    string
	}{
		{"linux", "12.9", "cuda12"},
		{"linux", "13.0", "cuda13"},
		{"linux", "14.1", "cuda13"},
		{"linux", "", "cuda12"},
		{"linux", "unknown", "cuda12"},
		{"windows", "13.0", "cuda12"},
		{"windows", "12.4", "cuda12"},
	}
	for _, tt := range tests {
		t.Run(tt.os+"/"+tt.version, func(t *testing.T) {
			if got := cudaProcessor(tt.os, tt.version); got != tt.want {
				t.Errorf("processor: got %q, want %q", got, tt.want)
			}
		})
	}
}
