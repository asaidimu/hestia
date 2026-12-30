package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// validateModuleNames rejects duplicate module directory or package names
// across core_dir and modules_dir. The generated registry and CLI module
// resolution both address modules by name, so duplicates are ambiguous.
func (p *Project) validateModuleNames() error {
	if !p.Cfg.moduleScoped() {
		return nil
	}
	seenDir := map[string]string{}
	seenPkg := map[string]string{}
	for _, src := range p.modDirs {
		srcDir := filepath.Join(p.Root, src)
		entries, err := os.ReadDir(srcDir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("read %s: %w", srcDir, err)
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
				continue
			}
			modFile := filepath.Join(srcDir, e.Name(), "module.go")
			if _, err := os.Stat(modFile); err != nil {
				continue
			}
			name := e.Name()
			if prev, ok := seenDir[name]; ok && prev != modFile {
				return fmt.Errorf("duplicate module name %q: found at %s and %s", name, prev, modFile)
			}
			seenDir[name] = modFile

			pkg := extractPackageName(modFile)
			if pkg == "" {
				continue
			}
			if prev, ok := seenPkg[pkg]; ok && prev != modFile {
				return fmt.Errorf("duplicate module package %q: found at %s and %s", pkg, prev, modFile)
			}
			seenPkg[pkg] = modFile
		}
	}
	return nil
}

// validateSchemaLayout enforces the module/service ownership structure: every
// schema under core_dir or modules_dir must live in
// <module>/<service>/model/ (and migrations is never a service).
func (p *Project) validateSchemaLayout() error {
	if !p.Cfg.moduleScoped() {
		return nil
	}
	for _, src := range p.modDirs {
		srcDir := filepath.Join(p.Root, src)
		if _, err := os.Stat(srcDir); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		err := filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != srcDir {
					name := d.Name()
					if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
						return filepath.SkipDir
					}
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".schema.json") {
				return nil
			}
			rel, err := filepath.Rel(srcDir, path)
			if err != nil {
				return err
			}
			parts := strings.Split(filepath.ToSlash(rel), "/")
			if len(parts) < 4 || parts[2] != "model" || parts[1] == "migrations" {
				return fmt.Errorf("schema %s is outside the module service model layout; expected %s/<module>/<service>/model/<name>.schema.json",
					filepath.ToSlash(path), src)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// validateCollectionNames checks that collection/schema names are unique
// across all modules. Per-module lockfiles hide collisions from anansi, so
// hestia checks schemas and existing lockfiles globally before migrating.
func (p *Project) validateCollectionNames() error {
	if !p.Cfg.moduleScoped() {
		return nil
	}
	type owner struct {
		module string
		source string
	}
	global := map[string]owner{}
	addGlobal := func(modName, name, source string) error {
		if name == "" {
			return nil
		}
		if prev, ok := global[name]; ok && prev.module != modName {
			return fmt.Errorf("collection %q is defined in both module %q (%s) and module %q (%s)", name, prev.module, prev.source, modName, source)
		}
		if _, ok := global[name]; !ok {
			global[name] = owner{module: modName, source: source}
		}
		return nil
	}

	for _, modDir := range p.allModuleDirs() {
		modName := filepath.Base(modDir)
		localSchemas := map[string]string{}

		err := filepath.WalkDir(modDir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != modDir {
					n := d.Name()
					if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") {
						return filepath.SkipDir
					}
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".schema.json") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var s struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(data, &s); err != nil {
				// Let the schema parser report malformed schemas with more context.
				return nil
			}
			if s.Name == "" {
				return nil
			}
			source := filepath.ToSlash(path)
			if prev, ok := localSchemas[s.Name]; ok && prev != source {
				return fmt.Errorf("collection %q appears in more than one schema in module %q: %s and %s", s.Name, modName, prev, source)
			}
			localSchemas[s.Name] = source
			return addGlobal(modName, s.Name, source)
		})
		if err != nil {
			return err
		}

		lockPath := filepath.Join(modDir, "migrations", "schemas.lock.json")
		data, err := os.ReadFile(lockPath)
		if err == nil {
			var lock struct {
				Schemas map[string]json.RawMessage `json:"schemas"`
			}
			if err := json.Unmarshal(data, &lock); err != nil {
				return fmt.Errorf("parse lockfile %s: %w", filepath.ToSlash(lockPath), err)
			}
			names := make([]string, 0, len(lock.Schemas))
			for name := range lock.Schemas {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				if err := addGlobal(modName, name, filepath.ToSlash(lockPath)); err != nil {
					return err
				}
			}
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("read lockfile %s: %w", filepath.ToSlash(lockPath), err)
		}
	}
	return nil
}

func (p *Project) validateModuleProject() error {
	if err := p.validateModuleNames(); err != nil {
		return err
	}
	if err := p.validateSchemaLayout(); err != nil {
		return err
	}
	return p.validateCollectionNames()
}

// moduleHasSchemas reports whether moduleDir contains any schema file.
func moduleHasSchemas(moduleDir string) bool {
	found := false
	_ = filepath.WalkDir(moduleDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || found {
			if found {
				return filepath.SkipAll
			}
			return nil
		}
		if d.IsDir() {
			if path != moduleDir {
				n := d.Name()
				if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".schema.json") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// renameGeneratedModels renames anansi's <entity>.schema.model.go outputs to
// hestia's <entity>.model.go convention in module-scoped projects. anansi
// replaces only the final .json extension, so hestia corrects the generated
// filename after each successful codegen run. Legacy projects keep the old
// naming until they adopt the module-scoped layout.
func (p *Project) renameGeneratedModels() error {
	if !p.Cfg.moduleScoped() {
		return nil
	}
	for _, modDir := range p.allModuleDirs() {
		services, err := os.ReadDir(modDir)
		if err != nil {
			continue
		}
		for _, svc := range services {
			if !svc.IsDir() || strings.HasPrefix(svc.Name(), ".") || strings.HasPrefix(svc.Name(), "_") || svc.Name() == "migrations" {
				continue
			}
			modelDir := filepath.Join(modDir, svc.Name(), "model")
			entries, err := os.ReadDir(modelDir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				name := e.Name()
				if !strings.HasSuffix(name, ".schema.model.go") {
					continue
				}
				oldPath := filepath.Join(modelDir, name)
				newPath := filepath.Join(modelDir, strings.TrimSuffix(name, ".schema.model.go")+".model.go")
				if err := os.Rename(oldPath, newPath); err != nil {
					return fmt.Errorf("rename %s: %w", oldPath, err)
				}
				fmt.Printf("Renamed %s -> %s\n", filepath.ToSlash(oldPath), filepath.ToSlash(newPath))
			}
		}
	}
	return nil
}

// moduleServiceNames lists service directories directly inside moduleDir.
// migrations is reserved for the module's migration package and never a
// service.
func (p *Project) moduleServiceNames(moduleDir string) ([]string, error) {
	entries, err := os.ReadDir(moduleDir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") || e.Name() == "migrations" {
			continue
		}
		dir := filepath.Join(moduleDir, e.Name())
		if isServiceDir(dir) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func isServiceDir(dir string) bool {
	for _, marker := range []string{"service.go", "registrations.go", "handler.go"} {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return true
		}
	}
	return false
}
