package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// commandFuncName derives the generated Go function name for a command:
// "worker" -> "WorkerModules", "my-app" -> "MyAppModules".
func commandFuncName(name string) string {
	parts := strings.FieldsFunc(name, func(r rune) bool {
		return r == '-' || r == '_' || r == ' ' || r == '.'
	})
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String() + "Modules"
}

// commandMainContent returns the main.go source for a command entry point.
func commandMainContent(modulePath, autogenDir, projectName, funcName string) string {
	return fmt.Sprintf(`package main

import (
	"os"

	hestia "github.com/asaidimu/hestia/core"
	hestiasqlite "github.com/asaidimu/hestia/core/persistence/sqlite"
	%q
)

var version = "dev"

func main() {
	app, err := hestia.Setup(hestia.SetupConfig{
		Version:      version,
		ProjectName:  %q,
		// Default embedded SQLite backend. Swap for a custom
		// runtime.PersistenceFactory to use another database —
		// core links no driver unless you import one here.
		PersistenceFactory: hestiasqlite.Default(""),
		Modules: autogen.%s(),
	})

	if err != nil {
		panic(err)
	}

	if err := app.Start(); err != nil {
		panic(err)
	}
	defer app.Close()

	os.Stdout.Sync()
	select {}
}
`, modulePath+"/"+filepath.ToSlash(autogenDir), projectName, funcName)
}

// isHestiaModule walks up from root looking for go.mod declaring the hestia
// library module path.
func isHestiaModule(root string) bool {
	dir := root
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			for i := 0; i < len(data); i++ {
				if data[i] == '\n' || data[i] == '\r' || i == len(data)-1 {
					end := i
					if i == len(data)-1 {
						end = i + 1
					}
					line := string(data[:end])
					if strings.HasPrefix(line, "module ") {
						return strings.TrimSpace(line[7:]) == hestiaLibraryModule
					}
					return false
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

const hestiaLibraryModule = "github.com/asaidimu/hestia"

// warnDeprecated prints the one-line warning the deprecated command
// spellings emit before forwarding to their canonical replacement.
func warnDeprecated(old, replacement string) {
	fmt.Fprintf(os.Stderr, "Warning: %s is deprecated; use %q instead.\n", old, replacement)
}
