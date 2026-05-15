package templates_test

import (
	"bytes"
	"testing"
	"testing/fstest"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/web/templates"
)

func TestNewCacheParsesPagesWithLayoutAndPartials(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{
		"base.tmpl":          {Data: []byte(`{{define "base"}}base:{{template "nav" .}}:{{template "main" .}}{{end}}`)},
		"partials/nav.tmpl":  {Data: []byte(`{{define "nav"}}nav{{end}}`)},
		"pages/home.tmpl":    {Data: []byte(`{{define "main"}}home {{.Name}}{{end}}`)},
		"pages/account.tmpl": {Data: []byte(`{{define "main"}}account{{end}}`)},
	}

	cache, err := templates.NewCache(fsys)

	assert.Nil(t, err)
	assert.NotNil(t, cache["home.tmpl"])
	assert.NotNil(t, cache["account.tmpl"])

	var buf bytes.Buffer
	err = cache["home.tmpl"].ExecuteTemplate(&buf, "base", map[string]string{"Name": "Pat"})

	assert.Nil(t, err)
	assert.Equal(t, buf.String(), "base:nav:home Pat")
}
