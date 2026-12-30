package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// runRegistryBootstrap writes a temporary Go main package that loads the
// project's generated module registry against an in-memory SQLite database,
// runs it with the sqlite_fts5 tag, and returns the JSON file it produced.
// source builds the main.go source from the resolved registry function name
// and the project name; its program receives an output file path as os.Args[1].
func (p *Project) runRegistryBootstrap(command string, source func(funcName, projectName string) string) ([]byte, error) {
	funcName, err := p.routeRegistryFunc(command)
	if err != nil {
		return nil, err
	}
	registry := filepath.Join(p.Root, p.autoDir, "modules.go")
	if _, err := os.Stat(registry); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("generated module registry not found at %s: run 'hestia generate modules' first", filepath.ToSlash(registry))
		}
		return nil, fmt.Errorf("stat %s: %w", registry, err)
	}

	absRoot, err := filepath.Abs(p.Root)
	if err != nil {
		return nil, fmt.Errorf("resolve project root: %w", err)
	}
	tmpDir, err := os.MkdirTemp(absRoot, ".hestia-bootstrap-*")
	if err != nil {
		return nil, fmt.Errorf("create generator directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	mainPath := filepath.Join(tmpDir, "main.go")
	if err := os.WriteFile(mainPath, []byte(source(funcName, filepath.Base(absRoot))), 0644); err != nil {
		return nil, fmt.Errorf("write generator: %w", err)
	}

	tmpOut, err := os.CreateTemp("", "hestia-bootstrap-*.json")
	if err != nil {
		return nil, fmt.Errorf("create temporary output: %w", err)
	}
	outPathTmp := tmpOut.Name()
	tmpOut.Close()
	defer os.Remove(outPathTmp)

	run := exec.Command("go", "run", "-tags", "sqlite_fts5", mainPath, outPathTmp)
	run.Dir = absRoot
	if out, err := run.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("registry bootstrap failed: %w\n%s", err, strings.TrimSpace(string(out)))
	}

	raw, err := os.ReadFile(outPathTmp)
	if err != nil {
		return nil, fmt.Errorf("read generated output: %w", err)
	}
	return raw, nil
}
