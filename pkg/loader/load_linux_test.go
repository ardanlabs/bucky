package loader

import (
	"os"
	"testing"

	"github.com/ebitengine/purego"
)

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
