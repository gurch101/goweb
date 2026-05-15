# Phase 3: Data Integrity and Templating

## Templates

Templates live under `ui/html` and are embedded into the binary. `templates.NewCache` parses:

- `base.tmpl`
- `partials/*.tmpl`
- each `pages/*.tmpl`

Handlers render through:

```go
app.render(w, http.StatusOK, "home.tmpl", data)
```

The cache is built once at startup and safely reused for requests.

## Validation

`internal/platform/validator` keeps validation rules in Go code instead of struct tags:

```go
v := validator.New()
v.Check(validator.NotBlank(name), "name", "must be provided")
if !v.Valid() {
    // return form errors
}
```

Validation errors are stored in `FieldErrors`.
