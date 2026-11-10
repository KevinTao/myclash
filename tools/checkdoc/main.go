// Command checkdoc 检查 Go 源文件的声明是否都有注释。
//
// 规则：包、类型、接口方法、函数与方法、包级导出常量/变量都要求有文档注释；
// 跳过生成代码与测试文件。退出码 1 表示存在问题。
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// main 按命令行参数扫描目录并报告缺少注释的声明。
func main() {
	root := flag.String("root", ".", "模块根目录")
	minLines := flag.Int("min", 1, "注释最少行数")
	flag.Parse()

	fset := token.NewFileSet()
	problems := map[string][]string{}
	hasDoc := map[string]bool{}

	_ = filepath.WalkDir(*root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "build", "dist", "testdata", "resources", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if perr != nil {
			dir := filepath.Dir(path)
			problems[dir] = append(problems[dir], perr.Error())
			return nil
		}
		if generated(f) {
			return nil
		}
		dir := filepath.Dir(path)
		if f.Doc != nil && len(f.Doc.List) >= *minLines {
			hasDoc[dir] = true
		}
		check(fset, path, f, *minLines, problems)
		return nil
	})

	for dir := range problems {
		if !hasDoc[dir] {
			problems[dir] = append(problems[dir], "缺少包注释")
		}
	}
	if len(problems) == 0 {
		return
	}

	dirs := make([]string, 0, len(problems))
	for dir := range problems {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)

	total := 0
	for _, dir := range dirs {
		sort.Strings(problems[dir])
		for _, p := range problems[dir] {
			fmt.Println(p)
			total++
		}
	}
	fmt.Fprintf(os.Stderr, "checkdoc: %d 处缺少或过短的注释\n", total)
	os.Exit(1)
}

// check 检查单个文件的声明注释，把问题追加到 problems。
func check(fset *token.FileSet, path string, f *ast.File, minLines int, problems map[string][]string) {
	dir := filepath.Dir(path)
	report := func(pos token.Pos, kind, name string, doc *ast.CommentGroup) {
		if doc == nil || len(doc.List) < minLines {
			problems[dir] = append(problems[dir],
				fmt.Sprintf("%s: %s %s 缺少注释", fset.Position(pos), kind, name))
		}
	}

	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				name = "方法 " + name
			}
			report(d.Pos(), "函数", name, d.Doc)

		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch sp := spec.(type) {
				case *ast.TypeSpec:
					report(sp.Pos(), "类型", sp.Name.Name, firstNonNil(sp.Doc, d.Doc))
					if iface, ok := sp.Type.(*ast.InterfaceType); ok {
						for _, m := range iface.Methods.List {
							if len(m.Names) == 0 {
								continue
							}
							report(m.Pos(), "接口方法", m.Names[0].Name, m.Doc)
						}
					}
					if st, ok := sp.Type.(*ast.StructType); ok {
						for _, field := range st.Fields.List {
							if len(field.Names) == 0 || !ast.IsExported(field.Names[0].Name) {
								continue
							}
							if field.Doc != nil || field.Comment != nil {
								continue
							}
							problems[dir] = append(problems[dir],
								fmt.Sprintf("%s: 导出字段 %s 缺少注释", fset.Position(field.Pos()), field.Names[0].Name))
						}
					}
				case *ast.ValueSpec:
					for i, name := range sp.Names {
						if !ast.IsExported(name.Name) {
							continue
						}
						var doc *ast.CommentGroup
						if sp.Doc != nil {
							doc = sp.Doc
						} else if i == 0 {
							doc = d.Doc
						}
						report(name.Pos(), "常量/变量", name.Name, doc)
					}
				}
			}
		}
	}
}

// firstNonNil 返回第一个非 nil 的注释组。
func firstNonNil(a, b *ast.CommentGroup) *ast.CommentGroup {
	if a != nil {
		return a
	}
	return b
}

// generated 判断文件是否由工具生成（包声明前的 DO NOT EDIT 标记）。
func generated(f *ast.File) bool {
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			break
		}
		for _, c := range cg.List {
			if strings.Contains(c.Text, "Code generated") && strings.Contains(c.Text, "DO NOT EDIT") {
				return true
			}
		}
	}
	return false
}
