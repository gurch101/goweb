package admin

import (
	"database/sql"
	"reflect"
	"strings"
	"time"
	"unicode"
)

type FieldDefinition struct {
	Name       string
	DBName     string
	Label      string
	GoType     string
	SQLiteType string
	Input      string
	Readonly   bool
	Hidden     bool
	Required   bool
	PrimaryKey bool
	ForeignKey *ForeignKeyDefinition
}

type ForeignKeyDefinition struct {
	ResourceSlug string
	Table        string
	Column       string
}

func ParseStructFields(model any) []FieldDefinition {
	t := reflect.TypeOf(model)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}

	fields := make([]FieldDefinition, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if sf.PkgPath != "" {
			continue
		}

		dbName := columnName(sf)
		if dbName == "-" {
			continue
		}

		fd := FieldDefinition{
			Name:   sf.Name,
			DBName: dbName,
			Label:  humanize(sf.Name),
			GoType: goTypeName(sf.Type),
			Input:  defaultInput(sf.Type),
		}

		for key, value := range parseAdminTag(sf.Tag.Get("admin")) {
			switch key {
			case "label":
				fd.Label = value
			case "input":
				fd.Input = value
			case "readonly":
				fd.Readonly = value == "" || value == "true"
			case "hidden":
				fd.Hidden = value == "" || value == "true"
			case "required":
				fd.Required = value == "" || value == "true"
			case "pk", "primary", "primarykey":
				fd.PrimaryKey = value == "" || value == "true"
			case "fk":
				fd.ForeignKey = &ForeignKeyDefinition{Table: value, ResourceSlug: singularSlug(value)}
			}
		}
		if fd.Input == "" {
			fd.Input = "text"
		}

		fields = append(fields, fd)
	}

	return fields
}

func parseAdminTag(tag string) map[string]string {
	values := map[string]string{}
	for _, part := range strings.Split(tag, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, value, ok := strings.Cut(part, ":")
		if !ok {
			values[part] = "true"
			continue
		}
		values[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return values
}

func columnName(sf reflect.StructField) string {
	if db := sf.Tag.Get("db"); db != "" {
		return strings.Split(db, ",")[0]
	}
	if json := sf.Tag.Get("json"); json != "" {
		return strings.Split(json, ",")[0]
	}
	return snakeCase(sf.Name)
}

func goTypeName(t reflect.Type) string {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t {
	case reflect.TypeOf(sql.NullString{}):
		return "string"
	case reflect.TypeOf(sql.NullInt64{}):
		return "int64"
	case reflect.TypeOf(sql.NullBool{}):
		return "bool"
	case reflect.TypeOf(sql.NullFloat64{}):
		return "float64"
	case reflect.TypeOf(sql.NullTime{}):
		return "time.Time"
	}
	if t.PkgPath() == "time" && t.Name() == "Time" {
		return "time.Time"
	}
	return t.Name()
}

func defaultInput(t reflect.Type) string {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t {
	case reflect.TypeOf(time.Time{}), reflect.TypeOf(sql.NullTime{}):
		return "date"
	case reflect.TypeOf(sql.NullBool{}):
		return "checkbox"
	}
	if t.Kind() == reflect.Bool {
		return "checkbox"
	}
	return "text"
}

func humanize(value string) string {
	words := strings.Split(snakeCase(value), "_")
	for i, word := range words {
		if word == "" {
			continue
		}
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}

func snakeCase(value string) string {
	if value == "" {
		return ""
	}

	runes := []rune(value)
	var b strings.Builder
	for i, r := range runes {
		if i > 0 && shouldAddSnakeSeparator(runes, i) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

func shouldAddSnakeSeparator(runes []rune, i int) bool {
	current := runes[i]
	if !unicode.IsUpper(current) {
		return false
	}

	previous := runes[i-1]
	if unicode.IsLower(previous) || unicode.IsDigit(previous) {
		return true
	}

	next := rune(0)
	if i+1 < len(runes) {
		next = runes[i+1]
	}
	return unicode.IsUpper(previous) && next != 0 && unicode.IsLower(next)
}

func singularSlug(table string) string {
	slug := strings.ReplaceAll(table, "_", "-")
	if strings.HasSuffix(slug, "ies") {
		return strings.TrimSuffix(slug, "ies") + "y"
	}
	if strings.HasSuffix(slug, "s") {
		return strings.TrimSuffix(slug, "s")
	}
	return slug
}
