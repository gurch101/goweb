package domain_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDomainsHaveDTOsWithJSONTags(t *testing.T) {
	root := "."
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		dir := filepath.Join(root, entry.Name())
		dtoPath := filepath.Join(dir, "dto.go")
		if _, err := os.Stat(dtoPath); err != nil {
			t.Fatalf("domain %s must define dto.go", entry.Name())
		}

		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, dtoPath, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", dtoPath, err)
		}

		hasStruct := false
		ast.Inspect(file, func(n ast.Node) bool {
			typeSpec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				return true
			}
			hasStruct = true
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 {
					continue
				}
				if field.Tag == nil || !strings.Contains(field.Tag.Value, `json:"`) {
					t.Fatalf("%s.%s field %s must have a json tag", entry.Name(), typeSpec.Name.Name, field.Names[0].Name)
				}
			}
			return true
		})
		if !hasStruct {
			t.Fatalf("%s must define at least one DTO struct in dto.go", dtoPath)
		}
	}
}
