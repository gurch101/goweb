package architecture_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type sourceFile struct {
	Path string
	File *ast.File
	Fset *token.FileSet
}

func TestProductionDBCallsUseContextVariants(t *testing.T) {
	for _, src := range productionFiles(t) {
		ast.Inspect(src.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			switch sel.Sel.Name {
			case "Exec", "Query", "QueryRow":
				if len(call.Args) == 0 {
					return true
				}
				t.Fatalf("%s: use %sContext with context.Context as the first argument", src.position(call), sel.Sel.Name)
			}
			return true
		})
	}
}

func TestProductionBodyParsingIsSizeLimited(t *testing.T) {
	for _, src := range productionFiles(t) {
		ast.Inspect(src.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			if sel.Sel.Name == "ParseForm" {
				if !functionContainsCall(src, enclosingFunc(src.File, call), "MaxBytesReader") {
					t.Fatalf("%s: ParseForm must be guarded by http.MaxBytesReader", src.position(call))
				}
			}
			if sel.Sel.Name == "ReadAll" {
				if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == "io" {
					if !callContainsSelector(call, "MaxBytesReader") {
						t.Fatalf("%s: io.ReadAll must read from http.MaxBytesReader or another explicit limit", src.position(call))
					}
				}
			}
			if sel.Sel.Name == "Decode" {
				if !functionContainsCall(src, enclosingFunc(src.File, call), "MaxBytesReader") {
					t.Fatalf("%s: JSON decoding request bodies must be guarded by http.MaxBytesReader", src.position(call))
				}
			}
			return true
		})
	}
}

func TestProductionGoroutinesAreCentralized(t *testing.T) {
	allowed := map[string]bool{
		filepath.ToSlash("internal/platform/background/background.go"): true,
		filepath.ToSlash("cmd/web/main.go"):                            true,
	}

	for _, src := range productionFiles(t) {
		if allowed[filepath.ToSlash(src.Path)] {
			continue
		}
		ast.Inspect(src.File, func(n ast.Node) bool {
			if stmt, ok := n.(*ast.GoStmt); ok {
				t.Fatalf("%s: start background work through background.Background instead of raw go statements", src.position(stmt))
			}
			return true
		})
	}
}

func TestProductionCodeDoesNotUseContextBackgroundInRequestPaths(t *testing.T) {
	allowed := map[string]bool{
		filepath.ToSlash("cmd/web/main.go"):        true,
		filepath.ToSlash("cmd/web/application.go"): true,
		filepath.ToSlash("cmd/go-admin/main.go"):   true,
	}

	for _, src := range productionFiles(t) {
		if allowed[filepath.ToSlash(src.Path)] {
			continue
		}
		ast.Inspect(src.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Background" {
				return true
			}
			if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == "context" {
				t.Fatalf("%s: request-path code should propagate context instead of using context.Background", src.position(call))
			}
			return true
		})
	}
}

func TestProductionCodeDoesNotUseShellUnsafeOrInsecureTLS(t *testing.T) {
	for _, src := range productionFiles(t) {
		for _, imp := range src.File.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			switch path {
			case "os/exec":
				t.Fatalf("%s: os/exec requires a dedicated security review before use", src.position(imp))
			case "unsafe":
				t.Fatalf("%s: unsafe package is not allowed in production code", src.position(imp))
			}
		}

		ast.Inspect(src.File, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok || key.Name != "InsecureSkipVerify" {
				return true
			}
			if value, ok := kv.Value.(*ast.Ident); ok && value.Name == "true" {
				t.Fatalf("%s: InsecureSkipVerify must not be true", src.position(kv))
			}
			return true
		})
	}
}

func productionFiles(t *testing.T) []sourceFile {
	t.Helper()

	root := repoRoot(t)
	var files []sourceFile
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "bin", "tmp":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "docs/") {
			return nil
		}

		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		files = append(files, sourceFile{Path: rel, File: file, Fset: fset})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

func repoRoot(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find repo root")
		}
		dir = parent
	}
}

func (s sourceFile) position(n ast.Node) string {
	pos := s.Fset.Position(n.Pos())
	return filepath.ToSlash(s.Path) + ":" + itoa(pos.Line)
}

func enclosingFunc(file *ast.File, target ast.Node) *ast.FuncDecl {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if target.Pos() >= fn.Body.Pos() && target.End() <= fn.Body.End() {
			return fn
		}
	}
	return nil
}

func functionContainsCall(src sourceFile, fn *ast.FuncDecl, name string) bool {
	if fn == nil {
		return false
	}
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if callName(call) == name {
			found = true
			return false
		}
		return true
	})
	return found
}

func callContainsSelector(call *ast.CallExpr, name string) bool {
	found := false
	ast.Inspect(call, func(n ast.Node) bool {
		if nested, ok := n.(*ast.CallExpr); ok && callName(nested) == name {
			found = true
			return false
		}
		return true
	})
	return found
}

func callName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	default:
		return ""
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
