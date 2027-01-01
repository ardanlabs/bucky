package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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

// =============================================================================

// obsoleteFiles selects only paths owned by the previous release that the
// replacement doesn't ship. Neither the local record nor the publisher's
// manifest alone is enough to authorize removal.
func obsoleteFiles(ctx context.Context, dest string, m *manifest, current manifestAsset) (manifestAsset, error) {
	record, err := ReadInstallRecord(dest)
	if errors.Is(err, os.ErrNotExist) {
		return manifestAsset{}, nil
	}
	if err != nil {
		return manifestAsset{}, err
	}
	old := record.Asset
	// Avoid fetching a second manifest when the new bundle replaces every path.
	for _, paths := range []map[string]string{current.Files, current.Links} {
		for name := range paths {
			delete(old.Files, name)
			delete(old.Links, name)
		}
	}
	if len(old.Files) == 0 && len(old.Links) == 0 {
		return manifestAsset{}, nil
	}
	if len(current.Files) == 0 && len(current.Links) == 0 {
		return manifestAsset{}, ErrNoFileDigests
	}
	if record.Tag != m.Tag {
		if err := VersionIsValid(record.Tag); err != nil {
			return manifestAsset{}, err
		}
		m, _, err = fetchManifest(ctx, record.Tag, record.ManifestSHA256)
		if err != nil {
			return manifestAsset{}, fmt.Errorf("fetching previous release manifest: %w", err)
		}
	}
	published, ok := m.assetFor(old.URL)
	if !ok || published.SHA256 == "" || !strings.EqualFold(old.SHA256, published.SHA256) {
		return manifestAsset{}, fmt.Errorf("%w: previous archive %s", ErrRecordMismatch, old.URL)
	}

	for _, paths := range []map[string]string{old.Files, old.Links} {
		for name := range paths {
			if published.Files[name] == "" && published.Links[name] == "" {
				delete(paths, name)
				continue
			}
			if !strings.EqualFold(old.Files[name], published.Files[name]) || old.Links[name] != published.Links[name] {
				return manifestAsset{}, fmt.Errorf("%w: previous release metadata for %s", ErrRecordMismatch, name)
			}
		}
	}
	return manifestAsset{Files: old.Files, Links: old.Links}, nil
}

// checkObsolete runs before extraction and again immediately before removal so
// a local change during the download isn't discarded. Keep all access rooted
// in dest, including when a parent directory is a symlink.
func (a manifestAsset) checkObsolete(dest string, remove bool) error {
	if len(a.Files) == 0 && len(a.Links) == 0 {
		return nil
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer root.Close()
	files := root.FS()
	for _, paths := range []map[string]string{a.Files, a.Links} {
		for name := range paths {
			info, err := fs.Lstat(files, name)
			if errors.Is(err, os.ErrNotExist) {
				delete(paths, name)
				continue
			}
			if err != nil {
				return err
			}
			state, err := verifyPath(files, name, info.Mode(), a.Files[name], a.Links[name])
			if err != nil {
				return err
			}
			if state != FileVerified {
				return fmt.Errorf("%w: refusing to remove modified path %s", ErrRecordMismatch, name)
			}
			if remove {
				if err := root.Remove(filepath.FromSlash(name)); err != nil {
					return fmt.Errorf("removing obsolete file: %w", err)
				}
			}
		}
	}
	return nil
}
