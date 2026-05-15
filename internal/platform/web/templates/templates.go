package templates

import (
	"html/template"
	"io/fs"
	"path/filepath"
)

type Cache map[string]*template.Template

func NewCache(fsys fs.FS) (Cache, error) {
	pages, err := fs.Glob(fsys, "pages/*.tmpl")
	if err != nil {
		return nil, err
	}

	cache := make(Cache, len(pages))
	for _, page := range pages {
		name := filepath.Base(page)
		patterns := []string{
			"base.tmpl",
			"partials/*.tmpl",
			page,
		}

		ts, err := template.ParseFS(fsys, patterns...)
		if err != nil {
			return nil, err
		}
		cache[name] = ts
	}

	return cache, nil
}
