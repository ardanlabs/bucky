package cmd

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ardanlabs/bucky/pkg/download"
	"github.com/urfave/cli/v2"
)

var errOffline = errors.New("offline")

type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, errOffline }

// The cases that want errOffline pass the check and go on to download.
func TestInstallComparesRequestedFlags(t *testing.T) {
	transport := http.DefaultTransport
	http.DefaultTransport = offlineTransport{}
	t.Cleanup(func() { http.DefaultTransport = transport })

	installed := &download.InstallRecord{Tag: "v1.9.5", Arch: runtime.GOARCH, OS: runtime.GOOS, Processor: "cuda"}
	darwin := &download.InstallRecord{Tag: "v1.9.5", Arch: "arm64", OS: "darwin", Processor: "cpu"}
	otherOS := "windows"
	if runtime.GOOS == otherOS {
		otherOS = "linux"
	}
	// The libraries for another OS, without the one this host loads.
	foreign := &download.InstallRecord{Tag: "v1.9.5", Arch: runtime.GOARCH, OS: otherOS, Processor: "cpu"}

	digest := strings.Repeat("a", 64)
	pinned := &download.InstallRecord{Tag: "v1.9.5", Arch: runtime.GOARCH, OS: runtime.GOOS, Processor: "cpu", ManifestSHA256: digest}

	tests := []struct {
		name    string
		library string // file in the directory, the one of this host by default
		record  *download.InstallRecord
		args    []string
		wantErr error
	}{
		{name: "no flags", record: installed},
		{name: "no flags without record"},
		{name: "empty processor", record: installed, args: []string{"-p", ""}},
		{name: "same processor", record: installed, args: []string{"-p", "cuda"}},
		{name: "processor alias", record: installed, args: []string{"-p", "cuda12"}},
		{name: "darwin processor alias", record: darwin, args: []string{"-p", "metal"}},
		{name: "same os and version", record: installed, args: []string{"-os", runtime.GOOS, "-v", "v1.9.5"}},
		{name: "latest version", record: installed, args: []string{"-v", "latest"}},
		{name: "other processor", record: installed, args: []string{"-p", "cpu"}, wantErr: download.ErrRecordMismatch},
		{name: "other cuda", record: installed, args: []string{"-p", "cuda13"}, wantErr: download.ErrRecordMismatch},
		{name: "other os", record: installed, args: []string{"-os", otherOS}, wantErr: download.ErrRecordMismatch},
		{name: "other version", record: installed, args: []string{"-v", "v1.9.6"}, wantErr: download.ErrRecordMismatch},
		{name: "same digest", record: pinned, args: []string{"-v", "v1.9.5@sha256:" + strings.ToUpper(digest)}},
		{name: "other digest", record: pinned, args: []string{"-v", "v1.9.5@sha256:" + strings.Repeat("b", 64)}, wantErr: download.ErrRecordMismatch},
		{name: "digest not in record", record: installed, args: []string{"-v", "v1.9.5@sha256:" + digest}, wantErr: download.ErrRecordMismatch},
		{name: "processor without record", args: []string{"-p", "cpu"}, wantErr: download.ErrNoInstallRecord},
		{name: "foreign, same flags", library: download.LibraryName(otherOS), record: foreign, args: []string{"-os", otherOS, "-p", "cpu"}},
		{name: "foreign, other processor", library: download.LibraryName(otherOS), record: foreign, args: []string{"-os", otherOS, "-p", "cuda"}, wantErr: download.ErrRecordMismatch},
		{name: "foreign, other version", library: download.LibraryName(otherOS), record: foreign, args: []string{"-os", otherOS, "-v", "v1.9.6"}, wantErr: download.ErrRecordMismatch},
		{name: "foreign, host os", library: download.LibraryName(otherOS), record: foreign, args: []string{"-os", runtime.GOOS}, wantErr: download.ErrRecordMismatch},
		{name: "foreign, no flags", library: download.LibraryName(otherOS), record: foreign, wantErr: download.ErrRecordMismatch},
		{name: "missing library, other processor", library: "other", record: installed, args: []string{"-p", "cpu"}, wantErr: download.ErrRecordMismatch},
		{name: "missing library, no flags", library: "other", record: installed, wantErr: errOffline},
		{name: "new directory", library: "other", args: []string{"-v", "v1.9.6"}, wantErr: errOffline},
		{name: "unknown processor with upgrade", record: installed, args: []string{"-u", "-p", "foo"}, wantErr: download.ErrUnknownProcessor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			library := tt.library
			if library == "" {
				library = download.LibraryName(runtime.GOOS)
			}
			if err := os.WriteFile(filepath.Join(dir, library), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if tt.record != nil {
				if err := download.WriteInstallRecord(dir, *tt.record); err != nil {
					t.Fatal(err)
				}
			}

			app := &cli.App{Commands: []*cli.Command{InstallCmd}}
			args := append([]string{"bucky", "install", "-q", "-lib", dir}, tt.args...)
			if err := app.Run(args); !errors.Is(err, tt.wantErr) {
				t.Errorf("install %q error = %v, want %v", tt.args, err, tt.wantErr)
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
