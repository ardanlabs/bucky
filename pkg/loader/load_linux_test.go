package loader

import (
	"os"
	"runtime"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/jupiterrider/ffi"
)

// Before glibc 2.42 the private libc has no ctype tables on threads it did not
// create, so the first native isspace or printf %f called from Go crashed.
func TestCallPreparesThread(t *testing.T) {
	if _, err := purego.Dlsym(purego.RTLD_DEFAULT, "dlmopen"); err != nil {
		t.Skip("libc lacks linker namespaces")
	}

	// Keep this thread so that the goroutine below gets a different one.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	libc, err := load("libc.so.6")
	if err != nil {
		t.Fatal(err)
	}
	ctype, err := libc.Prep("__ctype_b_loc", &ffi.TypePointer)
	if err != nil {
		t.Fatal(err)
	}

	ready := make(chan bool)
	go func() {
		runtime.LockOSThread()
		var table **uint16
		Call(ctype, unsafe.Pointer(&table))
		ready <- *table != nil
	}()
	if !<-ready {
		t.Fatal("private libc has no ctype table on a second OS thread")
	}
}

func TestPrivateGGML(t *testing.T) {
	path := os.Getenv("BUCKY_LIB")
	if path == "" {
		t.Skip("BUCKY_LIB not set")
	}
	if _, err := purego.Dlsym(purego.RTLD_DEFAULT, "dlmopen"); err != nil {
		t.Skip("libc lacks linker namespaces")
	}
	if _, err := os.Stat(GetLibraryFilename(path, "ggml")); os.IsNotExist(err) {
		t.Skip("no shared GGML companion")
	}

	var info func(uintptr, int32, *int) int32
	purego.RegisterLibFunc(&info, purego.RTLD_DEFAULT, "dlinfo")
	var registry uintptr
	for _, name := range []string{"whisper", "ggml"} {
		lib, err := LoadLibrary(path, name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := lib.Close(); err != nil {
				t.Error(err)
			}
		})

		const rtldDILMID = 1
		var id int
		if info(lib.Addr, rtldDILMID, &id) != 0 || id == 0 {
			t.Fatalf("%s: expected a private linker namespace", name)
		}
		addr, err := lib.Get("ggml_backend_dev_count")
		if err != nil {
			t.Fatal(err)
		}
		if registry != 0 && registry != addr {
			t.Fatal("engine and companion use different GGML registries")
		}
		registry = addr
	}
}
