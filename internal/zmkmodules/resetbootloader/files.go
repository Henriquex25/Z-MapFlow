// Package resetbootloader provides return to UF2 after a successful settings erase.
package resetbootloader

import (
	"embed"
	"io/fs"
)

//go:embed module
var sources embed.FS

func Files() map[string]string {
	files := map[string]string{}
	fs.WalkDir(sources, "module", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := sources.ReadFile(path)
		if err != nil {
			return err
		}
		files["zmapflow-reset/"+path[len("module/"):]] = string(data)
		return nil
	})
	return files
}
