package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/jupiterrider/ffi"
)

// LoadLibrary loads a whisper.cpp shared library by short name.
// The path can be an empty string to use the location set by the BUCKY_LIB env variable.
// The lib should be the "short name" for the library, for example: whisper, ggml, ggml-base, ggml-cpu.
func LoadLibrary(path, lib string) (ffi.Lib, error) {
	if path == "" && os.Getenv("BUCKY_LIB") != "" {
		path = os.Getenv("BUCKY_LIB")
	}

	// Ensure the library path is set.
	if path == "" {
		return ffi.Lib{}, fmt.Errorf("library path not specified and BUCKY_LIB env variable not set")
	}

	filename := GetLibraryFilename(path, lib)

	return load(filename)
}

// initThread prepares the calling OS thread for native code. It is replaced
// when the libraries live in a private libc namespace.
var initThread = func() {}

// Call prepares the current OS thread and invokes a function from a library
// opened by LoadLibrary. Go can run a goroutine on any OS thread, including
// threads the library's libc has never initialized. Use Call for native code
// that may reach isspace or printf %f: loading backends and models, inference,
// VAD, printing timings and benchmarks. Other functions can be called directly.
func Call(fn ffi.Fun, ret any, args ...any) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	initThread()
	fn.Call(ret, args...)
}

// GetLibraryFilename returns the full path to the library file for the given path and library name.
// The library name should be the "short name" (e.g., "whisper", "ggml", "ggml-cpu").
// The function returns the appropriate filename based on the current OS:
//   - Linux/FreeBSD: lib<name>.so
//   - Windows: <name>.dll
//   - Darwin: lib<name>.dylib
func GetLibraryFilename(path, lib string) string {
	switch runtime.GOOS {
	case "linux", "freebsd":
		return filepath.Join(path, fmt.Sprintf("lib%s.so", lib))
	case "windows":
		return filepath.Join(path, fmt.Sprintf("%s.dll", lib))
	case "darwin":
		return filepath.Join(path, fmt.Sprintf("lib%s.dylib", lib))
	default:
		return filepath.Join(path, lib)
	}
}
