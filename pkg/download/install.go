package download

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// AlreadyInstalled checks if whisper.cpp is already installed at the given
// libPath. It does this by checking for the presence of the library file
// corresponding to the current OS. If the library file exists, it returns
// true, indicating that whisper.cpp is already installed. If the library
// file does not exist, it returns false.
func AlreadyInstalled(libPath string) bool {
	if _, err := os.Stat(filepath.Join(libPath, LibraryName(runtime.GOOS))); !errors.Is(err, os.ErrNotExist) {
		return true
	}
	return false
}

// CheckInstalled reports whether the requested library is present without
// contacting the network. An empty OS selects the host. An empty processor or
// version accepts the installed one, as does "latest" for the version.
func CheckInstalled(libPath, operatingSystem, processor, version string) (bool, error) {
	target, err := ParseOS(cmp.Or(operatingSystem, runtime.GOOS))
	if err != nil {
		return false, ErrUnknownOS
	}
	if version == "latest" {
		version = ""
	}
	tag, pin, err := ParsePinnedVersion(version)
	if err != nil {
		return false, err
	}

	// An unrelated host library must never satisfy a cross-platform request.
	var found, other bool
	for _, platform := range []OS{Linux, Darwin, Windows} {
		info, err := os.Stat(filepath.Join(libPath, LibraryName(platform.String())))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() {
			return false, fmt.Errorf("%s is not a regular file", info.Name())
		}
		if platform == target {
			found = true
		} else {
			other = true
		}
	}
	if !found && other {
		return false, fmt.Errorf("%w: found libraries for another OS, requested %s", ErrRecordMismatch, target)
	}

	record, err := ReadInstallRecord(libPath)
	if errors.Is(err, os.ErrNotExist) {
		// A hand-built host library can satisfy a plain install, but we have
		// no evidence that it matches an explicit request.
		if found && (operatingSystem != "" || processor != "" || tag != "") {
			return false, ErrNoInstallRecord
		}
		return found, nil
	}
	if err != nil {
		return false, err
	}
	if record.OS != target.String() {
		return false, fmt.Errorf("%w: installed OS %s, requested %s", ErrRecordMismatch, record.OS, target)
	}
	if processor != "" {
		want, err := ParseProcessor(processor)
		if err != nil {
			return false, ErrUnknownProcessor
		}
		got, err := ParseProcessor(record.Processor)
		if err != nil || got.backend(target) != want.backend(target) {
			return false, fmt.Errorf("%w: installed processor %s, requested %s", ErrRecordMismatch, record.Processor, processor)
		}
	}
	if tag != "" && tag != record.Tag {
		return false, fmt.Errorf("%w: installed version %s, requested %s", ErrRecordMismatch, record.Tag, tag)
	}
	if pin != "" && !strings.EqualFold(pin, record.ManifestSHA256) {
		return false, fmt.Errorf("%w: installed %s does not match the requested manifest digest", ErrRecordMismatch, tag)
	}
	return found, nil
}

var execCommand = exec.Command

// HasCUDA checks if CUDA is available and returns (available, cudaVersion).
func HasCUDA() (bool, string) {
	if runtime.GOOS == "darwin" {
		return false, ""
	}

	cmd := execCommand("nvidia-smi")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err != nil {
		return false, ""
	}
	re := regexp.MustCompile(`CUDA (?:UMD )?Version:\s*([0-9.]+)`)
	matches := re.FindStringSubmatch(out.String())
	if len(matches) >= 2 {
		return true, matches[1]
	}
	return true, ""
}
