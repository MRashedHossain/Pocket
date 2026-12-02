package handlers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// gormTerminal are GORM methods that run a query and report failure only via
// the returned *gorm.DB's Error field.
var gormTerminal = map[string]bool{
	"Create": true, "Save": true, "Delete": true, "Update": true, "Updates": true,
	"Find": true, "First": true, "Take": true, "Scan": true, "Count": true, "Exec": true,
	"FirstOrCreate": true, "Pluck": true,
}

// TestNoIgnoredGormErrors fails if a handler runs a GORM query as a bare
// statement (e.g. `db.Create(&x)`), which silently drops its error.
// errcheck can't catch this because the call returns *gorm.DB, not error.
// Reads that intentionally ignore errors must say so with `_ =`.
func TestNoIgnoredGormErrors(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			stmt, ok := n.(*ast.ExprStmt)
			if !ok {
				return true
			}
			call, ok := stmt.X.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && gormTerminal[sel.Sel.Name] && isGormChain(sel.X) {
				t.Errorf("%s: result of %s() ignored; check .Error (use dbErr)", fset.Position(stmt.Pos()), sel.Sel.Name)
			}
			return true
		})
	}
}

// isGormChain reports whether expr is rooted at an identifier named db or tx,
// possibly through a chain of calls like db.Where(...).Order(...).
func isGormChain(expr ast.Expr) bool {
	for {
		switch e := expr.(type) {
		case *ast.Ident:
			return e.Name == "db" || e.Name == "tx" || e.Name == "q"
		case *ast.CallExpr:
			expr = e.Fun
		case *ast.SelectorExpr:
			expr = e.X
		default:
			return false
		}
	}
}
