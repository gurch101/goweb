package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"

	"github.com/gurch101/goweb/internal/admin"
	_ "modernc.org/sqlite"
)

func main() {
	if len(os.Args) < 2 || os.Args[1] != "gen" {
		fmt.Fprintln(os.Stderr, "usage: go-admin gen --table name --domain internal/domain/name --dsn ./tmp/goweb.db")
		os.Exit(2)
	}

	fs := flag.NewFlagSet("gen", flag.ExitOnError)
	table := fs.String("table", "", "SQLite table name")
	domain := fs.String("domain", "", "Domain folder")
	dsn := fs.String("dsn", "./tmp/goweb.db", "SQLite DSN")
	_ = fs.Parse(os.Args[2:])

	if *table == "" || *domain == "" {
		fmt.Fprintln(os.Stderr, "--table and --domain are required")
		os.Exit(2)
	}

	db, err := sql.Open("sqlite", *dsn)
	if err != nil {
		fatal(err)
	}
	defer func() {
		_ = db.Close()
	}()

	ctx := context.Background()
	columns, err := admin.InspectTable(ctx, db, *table)
	if err != nil {
		fatal(err)
	}
	fks, err := admin.InspectForeignKeys(ctx, db, *table)
	if err != nil {
		fatal(err)
	}
	if len(columns) == 0 {
		fatal(fmt.Errorf("table %q has no columns", *table))
	}

	if err := os.MkdirAll(*domain, 0o755); err != nil {
		fatal(err)
	}

	pkg := filepath.Base(*domain)
	typeName := exported(singular(*table))
	if err := writeGo(filepath.Join(*domain, singular(*table)+".go"), modelSource(pkg, typeName, columns, fks)); err != nil {
		fatal(err)
	}
	if err := writeGo(filepath.Join(*domain, "repository.go"), repositorySource(pkg, typeName, *table)); err != nil {
		fatal(err)
	}
	if err := writeGo(filepath.Join(*domain, "admin_init.go"), adminInitSource(pkg, typeName, *table, columns, fks)); err != nil {
		fatal(err)
	}
}

func modelSource(pkg, typeName string, columns []admin.ColumnInfo, fks []admin.ForeignKeyInfo) string {
	needsTime := false
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	for _, column := range columns {
		if column.GoType == "time.Time" {
			needsTime = true
		}
	}
	if needsTime {
		b.WriteString("import \"time\"\n\n")
	}
	fmt.Fprintf(&b, "type %s struct {\n", typeName)
	for _, column := range columns {
		tag := fmt.Sprintf(`db:"%s" json:"%s" admin:"%s"`, column.Name, column.Name, adminTag(column, fks))
		fmt.Fprintf(&b, "\t%s %s `%s`\n", exported(column.Name), column.GoType, tag)
	}
	b.WriteString("}\n")
	return b.String()
}

func repositorySource(pkg, typeName, table string) string {
	return fmt.Sprintf(`package %s

import (
	"database/sql"

	"github.com/gurch101/goweb/internal/admin"
)

type Repository struct {
	admin.BaseRepository
}

func NewRepository(db *sql.DB) Repository {
	return Repository{BaseRepository: admin.NewBaseRepository(db, %q, admin.GetFields(%q))}
}
`, pkg, table, singularSlug(table))
}

func adminInitSource(pkg, typeName, table string, columns []admin.ColumnInfo, fks []admin.ForeignKeyInfo) string {
	var b strings.Builder
	fmt.Fprintf(&b, `package %s

import (
	"database/sql"

	"github.com/gurch101/goweb/internal/admin"
)

func init() {
	admin.Register(admin.ResourceConfig{
		ResourceSlug: %q,
		ResourceLabel: %q,
		TableName: %q,
		Model: %s{},
		RepoFactory: func(db *sql.DB) admin.Repository {
			return NewRepository(db)
		},
	})
}
`, pkg, singularSlug(table), humanLabel(table), table, typeName)
	return b.String()
}

func adminTag(column admin.ColumnInfo, fks []admin.ForeignKeyInfo) string {
	parts := []string{"label:" + humanLabel(column.Name)}
	if column.PrimaryKey {
		parts = append(parts, "readonly")
	}
	if column.NotNull && !column.PrimaryKey {
		parts = append(parts, "required")
	}
	switch {
	case strings.Contains(strings.ToLower(column.Name), "email"):
		parts = append(parts, "input:email")
	case column.GoType == "time.Time":
		parts = append(parts, "input:date")
	default:
		parts = append(parts, "input:text")
	}
	for _, fk := range fks {
		if fk.From == column.Name {
			parts = append(parts, "fk:"+fk.ToTable)
		}
	}
	return strings.Join(parts, ";")
}

func writeGo(path, src string) error {
	formatted, err := format.Source([]byte(src))
	if err != nil {
		return fmt.Errorf("format %s: %w\n%s", path, err, src)
	}
	return os.WriteFile(path, formatted, 0o644)
}

func exported(value string) string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + strings.ToLower(part[1:])
		if strings.EqualFold(part, "id") {
			parts[i] = "ID"
		}
	}
	return strings.Join(parts, "")
}

func singular(value string) string {
	if strings.HasSuffix(value, "ies") {
		return strings.TrimSuffix(value, "ies") + "y"
	}
	return strings.TrimSuffix(value, "s")
}

func singularSlug(value string) string {
	return strings.ReplaceAll(singular(value), "_", "-")
}

func humanLabel(value string) string {
	parts := strings.Split(strings.ReplaceAll(value, "-", "_"), "_")
	for i, part := range parts {
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + strings.ToLower(part[1:])
	}
	return strings.Join(parts, " ")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
