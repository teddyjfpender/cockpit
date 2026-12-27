// Package arch checks the shape of the code: which package may import which, how large a
// file may grow, and that every package says what it is for.
package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const module = "github.com/teddyjfpender/cockpit/"

// layers lists what each part may import from this module, by prefix. The longest
// matching name applies. A part may always import its own sub-packages if it says so.
var layers = map[string][]string{
	"internal/domain":        {"internal/domain"},
	"internal/port":          {"internal/domain"},
	"internal/engine/canvas": {},
	"internal/engine/motion": {},
	"internal/engine/light":  {"internal/engine/canvas"},
	"internal/engine/plot":   {"internal/engine"},
	"internal/engine/fx":     {"internal/engine"},
	"internal/theme":         {"internal/engine/canvas", "internal/domain"},
	"internal/config":        {"internal/domain"},
	"internal/adapter":       {"internal/port", "internal/domain"},
	"internal/adapter/sim":   {"internal/port", "internal/domain", "internal/engine/motion"},
	"internal/ui/icon":       {},
	"internal/ui/frame":      {"internal/domain", "internal/port", "internal/engine", "internal/theme", "internal/ui/icon"},
	"internal/ui/kit":        {"internal/domain", "internal/port", "internal/engine", "internal/theme", "internal/ui/frame", "internal/ui/icon"},
	"internal/ui/hub":        {"internal/domain", "internal/port", "internal/config", "internal/ui/frame"},
	"internal/ui/depot":      {"internal/domain", "internal/port", "internal/config", "internal/ui/frame", "internal/ui/hub"},
	"internal/ui/ground":     {"internal/domain", "internal/port", "internal/config", "internal/ui/frame", "internal/ui/hub"},
	"internal/ui/live":       {"internal/domain", "internal/port", "internal/ui/frame", "internal/ui/hub", "internal/ui/depot"},
	"internal/ui/desk":       {"internal/domain", "internal/engine/canvas", "internal/theme", "internal/ui/frame", "internal/ui/kit", "internal/ui/hub", "internal/ui/depot", "internal/ui/icon"},
	"internal/ui/widget":     {"internal/port", "internal/domain", "internal/engine", "internal/theme", "internal/ui/frame", "internal/ui/kit", "internal/ui/icon"},
	"internal/ui/overlay":    {"internal/domain", "internal/port", "internal/engine", "internal/theme", "internal/ui/frame", "internal/ui/kit", "internal/ui/icon"},
	"internal/ui/screens":    {"internal/domain", "internal/port", "internal/engine", "internal/theme", "internal/ui/frame", "internal/ui/kit", "internal/ui/hub", "internal/ui/depot", "internal/ui/ground", "internal/ui/desk", "internal/ui/widget", "internal/ui/icon"},
	"internal/ui/shell":      {"internal/domain", "internal/port", "internal/config", "internal/engine", "internal/theme", "internal/ui"},
	"internal/ui/driver":     {"internal/engine/canvas", "internal/ui/shell"},
	"internal/app":           {"internal"},
	"cmd":                    {"internal/app", "internal/config", "internal/theme", "internal/ui/frame"},
	"tools":                  {"internal"},
	"test":                   {},
}

type file struct {
	path, dir string
	ast       *ast.File
	lines     int
}

func sources(t *testing.T) []file {
	t.Helper()
	root := filepath.Join("..", "..")
	var out []file
	set := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && d.Name() != ".." {
			return filepath.SkipDir
		}
		if filepath.Ext(p) != ".go" {
			return nil
		}
		f, err := parser.ParseFile(set, p, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		out = append(out, file{rel, rel[:strings.LastIndexByte(rel, '/')], f, set.File(f.FileStart).LineCount()})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) < 50 {
		t.Fatalf("found only %d files", len(out))
	}
	return out
}

func under(path, prefix string) bool { return path == prefix || strings.HasPrefix(path, prefix+"/") }

func TestImportsFollowTheLayers(t *testing.T) {
	for _, f := range sources(t) {
		if strings.HasSuffix(f.path, "_test.go") {
			continue
		}
		layer := ""
		for l := range layers {
			if under(f.dir, l) && len(l) > len(layer) {
				layer = l
			}
		}
		if layer == "" {
			t.Errorf("%s belongs to no layer: add %s to the table", f.path, f.dir)
			continue
		}
		for _, i := range f.ast.Imports {
			to, ours := strings.CutPrefix(strings.Trim(i.Path.Value, `"`), module)
			if !ours {
				continue
			}
			// Screens talk through frame messages. Only the list of screens knows them all.
			ok := f.dir == "internal/ui/screens" && under(to, f.dir)
			for _, allowed := range layers[layer] {
				ok = ok || under(to, allowed)
			}
			if !ok {
				t.Errorf("%s imports %s, which %s may not", f.path, to, layer)
			}
		}
	}
}

func TestEveryPackageSaysWhatItIsFor(t *testing.T) {
	said := map[string]bool{}
	for _, f := range sources(t) {
		said[f.dir] = said[f.dir] || f.ast.Doc != nil && len(f.ast.Doc.Text()) > 20
	}
	for dir, ok := range said {
		if !ok {
			t.Errorf("%s has no package comment", dir)
		}
	}
}

func TestFilesStaySmallEnoughToRead(t *testing.T) {
	const most = 650
	for _, f := range sources(t) {
		if f.lines > most {
			t.Errorf("%s has %d lines, more than %d", f.path, f.lines, most)
		}
	}
}

// huh's text boxes open $EDITOR on ctrl+e. Over SSH that would be a shell on the host for
// every visitor.
func TestNoTextBoxOpensAnEditor(t *testing.T) {
	for _, f := range sources(t) {
		safe := map[ast.Node]bool{}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := c.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if a, ok := sel.X.(*ast.CallExpr); ok && sel.Sel.Name == "ExternalEditor" && len(c.Args) == 1 {
				if v, ok := c.Args[0].(*ast.Ident); ok && v.Name == "false" {
					safe[a] = true
				}
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "huh" && sel.Sel.Name == "NewText" && !safe[c] {
				t.Errorf("%s: write huh.NewText().ExternalEditor(false)", f.path)
			}
			return true
		})
	}
}
