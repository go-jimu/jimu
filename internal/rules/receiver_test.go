package rules_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/go-jimu/jimu/internal/rules"
)

func TestReceiverNameNamesTheTypeOfEveryReceiverForm(t *testing.T) {
	src := `package p
func (T) A() {}
func (*T) B() {}
func (t *G[K]) C() {}
func (t G2[K, V]) D() {}
func (t *G2[K, V]) E() {}
`
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"A": "T", "B": "T", "C": "G", "D": "G2", "E": "G2"}
	for _, d := range f.Decls {
		fd := d.(*ast.FuncDecl)
		if got := rules.ReceiverName(fd.Recv.List[0].Type); got != want[fd.Name.Name] {
			t.Errorf("ReceiverName of %s = %q, want %q", fd.Name.Name, got, want[fd.Name.Name])
		}
	}
}
