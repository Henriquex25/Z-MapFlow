package firmware

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"z-mapflow/internal/keymapmeta"
	"z-mapflow/internal/models"
	"z-mapflow/internal/storage"
)

// KeymapBundle includes Kconfig, headers and plugin support files/snippets.
// A portrait build needs its custom screen sources as well as build.yaml.
// The existing West manifest stays user-owned; plugin dependencies are documented.
// The selected path supplies the stem, including when the user renames the file.
func KeymapBundle(path string, files []SourceFile, p models.Project) map[string][]byte {
	result := map[string][]byte{path: []byte(keymapmeta.Annotation(p) + files[0].Content)}
	stem := strings.TrimSuffix(path, filepath.Ext(path))
	for _, f := range files[1:] {
		if f.Name == files[1].Name {
			result[stem+".conf"] = []byte(f.Content)
			continue
		}
		if f.Name == "west.yml" {
			continue
		}
		if f.Name == "build.yaml" && filepath.Base(filepath.Dir(path)) == "config" {
			result[filepath.Join(filepath.Dir(filepath.Dir(path)), f.Name)] = []byte(f.Content)
		} else {
			result[filepath.Join(filepath.Dir(path), f.Name)] = []byte(f.Content)
		}
	}
	return result
}
func BundleConflicts(path string, bundle map[string][]byte) ([]string, error) {
	conflicts := []string{}
	for name, data := range bundle {
		if name == path {
			continue
		}
		existing, e := os.ReadFile(name)
		if e != nil && !os.IsNotExist(e) {
			return nil, e
		}
		if e == nil && string(existing) != string(data) {
			conflicts = append(conflicts, name)
		}
	}
	sort.Strings(conflicts)
	return conflicts, nil
}
func WriteKeymapBundle(path string, bundle map[string][]byte, overwrite bool) error {
	if !overwrite {
		conflicts, e := BundleConflicts(path, bundle)
		if e != nil {
			return e
		}
		if len(conflicts) > 0 {
			return fmt.Errorf("arquivos auxiliares já existem: %s", strings.Join(conflicts, ", "))
		}
	}
	for name, data := range bundle {
		if name == path {
			continue
		}
		if e := storage.AtomicWrite(name, data); e != nil {
			return e
		}
	}
	return storage.AtomicWrite(path, bundle[path])
}
