package mailer

import (
	"bytes"
	"context"
	"html/template"
	"io/fs"
	"path/filepath"
)

type Message struct {
	To      string
	Subject string
	HTML    string
	Text    string
}

type Sender interface {
	Send(ctx context.Context, msg Message) error
}

type Renderer struct {
	templates map[string]*template.Template
}

func NewRenderer(fsys fs.FS) (Renderer, error) {
	files, err := fs.Glob(fsys, "html/emails/*.tmpl")
	if err != nil {
		return Renderer{}, err
	}

	cache := make(map[string]*template.Template, len(files))
	for _, file := range files {
		name := filepath.Base(file)
		ts, err := template.ParseFS(fsys, file)
		if err != nil {
			return Renderer{}, err
		}
		cache[name] = ts
	}

	return Renderer{templates: cache}, nil
}

func (r Renderer) Render(name string, data any) (string, error) {
	ts, ok := r.templates[name]
	if !ok {
		return "", fs.ErrNotExist
	}

	var buf bytes.Buffer
	if err := ts.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}

type LogSender struct{}

func (LogSender) Send(context.Context, Message) error {
	return nil
}
