//go:build goleak

// Command goleak injects a package-level leak check into each Go test binary.
package main

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	// Keep the generated tests' dependency in go.mod during go mod tidy.
	_ "go.uber.org/goleak"
)

const testMain = `package %s

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m%s)
}
`

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	list := exec.Command("go", "list", "-json=Dir,Name,ImportPath,TestGoFiles,XTestGoFiles", "./...")
	list.Stderr = os.Stderr
	packages, err := list.Output()
	if err != nil {
		return fmt.Errorf("list packages: %w", err)
	}

	dir, err := os.MkdirTemp("", "servekit-goleak-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	replace := make(map[string]string)
	decoder := jsontext.NewDecoder(bytes.NewReader(packages))
	for {
		var pkg struct {
			Dir, Name, ImportPath     string
			TestGoFiles, XTestGoFiles []string
		}
		err := json.UnmarshalDecode(decoder, &pkg)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if len(pkg.TestGoFiles)+len(pkg.XTestGoFiles) == 0 {
			continue
		}

		options := ""
		if pkg.ImportPath == "github.com/marsolab/servekit/grpckit" {
			// VictoriaMetrics runs its summary rotation timer for the lifetime of the process.
			options = `, goleak.IgnoreAnyFunction("github.com/VictoriaMetrics/metrics.summariesSwapCron")`
		}

		file := filepath.Join(dir, fmt.Sprintf("%d_test.go", len(replace)))
		if err := os.WriteFile(file, fmt.Appendf(nil, testMain, pkg.Name, options), 0600); err != nil {
			return err
		}
		replace[filepath.Join(pkg.Dir, "zz_servekit_goleak_test.go")] = file
	}

	data, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		return err
	}
	overlay := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlay, data, 0600); err != nil {
		return err
	}

	test := exec.Command("go", "test", "-count=1", "-overlay", overlay, "./...")
	test.Stdout, test.Stderr = os.Stdout, os.Stderr
	return test.Run()
}
