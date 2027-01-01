package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// InstallRecordName is the metadata file written beside installed libraries.
const InstallRecordName = "bucky-install.json"

// InstallAsset records the selected archive and its expected extracted contents.
type InstallAsset struct {
	URL    string            `json:"url"`
	SHA256 string            `json:"sha256,omitempty"`
	Files  map[string]string `json:"files,omitempty"`
	Links  map[string]string `json:"links,omitempty"`
}

// InstallRecord describes a completed whisper.cpp library installation.
type InstallRecord struct {
	Version        int          `json:"version"`
	Tag            string       `json:"tag"`
	Arch           string       `json:"arch"`
	OS             string       `json:"os"`
	Processor      string       `json:"processor"`
	Installed      time.Time    `json:"installed"`
	ManifestSHA256 string       `json:"manifest_sha256,omitempty"`
	Asset          InstallAsset `json:"asset"`
}

// WriteInstallRecord writes record into libPath.
func WriteInstallRecord(libPath string, record InstallRecord) error {
	record.Version = 1
	body, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	if err := os.WriteFile(filepath.Join(libPath, InstallRecordName), body, 0o644); err != nil {
		return fmt.Errorf("writing install record: %w", err)
	}
	return nil
}

// ReadInstallRecord reads the installation metadata in libPath.
func ReadInstallRecord(libPath string) (*InstallRecord, error) {
	body, err := os.ReadFile(filepath.Join(libPath, InstallRecordName))
	if err != nil {
		return nil, err
	}
	var record InstallRecord
	if err := json.Unmarshal(body, &record); err != nil {
		return nil, fmt.Errorf("reading install record: %w", err)
	}
	return &record, nil
}

// staleFiles returns the paths in dest that belong to the recorded installation
// but not to current, the asset about to replace it. Left behind, a library such
// as libggml-vulkan.so would still be loaded as a backend.
//
// The record alone never decides what is deleted: a path must also be in the
// publisher manifest of the recorded release, and its contents must still be the
// recorded ones.
func staleFiles(ctx context.Context, dest string, m *manifest, current manifestAsset) ([]string, error) {
	previous, err := ReadInstallRecord(dest)
	if err != nil || VersionIsValid(previous.Tag) != nil {
		// A fresh install or a repair without a usable record owns no old files.
		return nil, nil
	}
	if previous.Tag != m.Tag {
		if m, _, err = fetchManifest(ctx, previous.Tag, ""); err != nil {
			return nil, fmt.Errorf("digests of the previous installation: %w", err)
		}
	}
	published, ok := m.assetFor(previous.Asset.URL)
	if !ok {
		return nil, nil
	}

	var stale []string
	add := func(name, want string, read func(string) (string, error)) error {
		if want == "" || current.Files[name] != "" || current.Links[name] != "" {
			return nil
		}
		path := filepath.Join(dest, filepath.FromSlash(name))
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if got, err := read(path); err != nil || !strings.EqualFold(got, want) {
			return fmt.Errorf("%w: refusing to remove modified file %s", ErrRecordMismatch, path)
		}
		stale = append(stale, path)
		return nil
	}
	for name := range published.Files {
		if err := add(name, previous.Asset.Files[name], hashFile); err != nil {
			return nil, err
		}
	}
	for name := range published.Links {
		if err := add(name, previous.Asset.Links[name], os.Readlink); err != nil {
			return nil, err
		}
	}
	return stale, nil
}
