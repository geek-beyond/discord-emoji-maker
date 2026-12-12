package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	files := token.NewFileSet()
	failed := false
	checkName := func(name *ast.Ident) {
		lower := strings.ToLower(name.Name)
		if strings.HasPrefix(lower, "fetch") || strings.HasPrefix(lower, "request") {
			fmt.Fprintf(os.Stderr, "%s: %s starts with Fetch or Request. Name the operation directly.\n", files.Position(name.Pos()), name.Name)
			failed = true
		}
	}

	for _, root := range os.Args[1:] {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || filepath.Ext(path) != ".go" {
				return nil
			}
			file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.FuncDecl:
					checkName(node.Name)
				case *ast.InterfaceType:
					for _, method := range node.Methods.List {
						for _, name := range method.Names {
							checkName(name)
						}
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}
