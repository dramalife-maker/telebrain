package harness

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// BuildFakeCodex builds cmd/fakecodex into a temporary directory of the test and returns the executable path.
func BuildFakeCodex(t testing.TB) string {
	t.Helper()
	name := "fakecodex"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	outputPath := filepath.Join(t.TempDir(), name)
	_, sourceFile, _, _ := runtime.Caller(0)
	command := exec.Command("go", "build", "-o", outputPath, "./cmd/fakecodex")
	command.Dir = filepath.Dir(filepath.Dir(sourceFile))
	command.Env = os.Environ()
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatal(fmt.Errorf("build fakecodex: %w\n%s", err, output))
	}
	return outputPath
}
