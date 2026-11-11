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

	scan := &scanner{
		fset:     token.NewFileSet(),
		minLines: *minLines,
		problems: map[string][]string{},
		hasDoc:   map[string]bool{},
	}
	if err := filepath.WalkDir(*root, scan.visit); err != nil {
		fmt.Fprintf(os.Stderr, "checkdoc: %v\n", err)
		os.Exit(2)
	}
	os.Exit(scan.report())
}

// scanner 收集扫描期间的问题。
type scanner struct {
	fset     *token.FileSet
	minLines int
	problems map[string][]string
	hasDoc   map[string]bool
}

// visit 处理一个文件或目录。
func (s *scanner) visit(path string, d fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	if d.IsDir() {
		if skipDir(d.Name()) {
			return filepath.SkipDir
		}
		return nil
	}
	if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
		return nil
	}
	return s.checkFile(path)
}

// skipDir 报告构建产物与第三方目录。
func skipDir(name string) bool {
	switch name {
	case ".git", "build", "dist", "testdata", "resources", "vendor":
		return true
	}
	return false
}

// checkFile 解析并检查一个文件。
func (s *scanner) checkFile(path string) error {
	f, err := parser.ParseFile(s.fset, path, nil, parser.ParseComments)
	dir := filepath.Dir(path)
	if err != nil {
		s.problems[dir] = append(s.problems[dir], err.Error())
		return nil
	}
	if generated(f) {
		return nil
	}
	if f.Doc != nil && len(f.Doc.List) >= s.minLines {
		s.hasDoc[dir] = true
	}
	check(s.fset, path, f, s.minLines, s.problems)
	return nil
}

// report 输出问题并返回进程退出码。
func (s *scanner) report() int {
	for dir := range s.problems {
		if !s.hasDoc[dir] {
			s.problems[dir] = append(s.problems[dir], "缺少包注释")
		}
	}
	if len(s.problems) == 0 {
		return 0
	}

	dirs := make([]string, 0, len(s.problems))
	for dir := range s.problems {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)

	total := 0
	for _, dir := range dirs {
		sort.Strings(s.problems[dir])
		for _, p := range s.problems[dir] {
			fmt.Println(p)
			total++
		}
	}
	fmt.Fprintf(os.Stderr, "checkdoc: %d 处缺少或过短的注释\n", total)
	return 1
}

// check 检查单个文件的声明注释，把问题追加到 problems。
func check(
	fset *token.FileSet,
	path string,
	f *ast.File,
	minLines int,
	problems map[string][]string,
) {
	c := &checker{fset: fset, dir: filepath.Dir(path), minLines: minLines, problems: problems}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			c.funcDecl(d)
		case *ast.GenDecl:
			c.genDecl(d)
		}
	}
}

// checker 是单文件的检查状态。
type checker struct {
	fset     *token.FileSet
	dir      string
	minLines int
	problems map[string][]string
}

// funcDecl 检查函数或方法。
func (c *checker) funcDecl(d *ast.FuncDecl) {
	name := d.Name.Name
	if d.Recv != nil && len(d.Recv.List) > 0 {
		name = "方法 " + name
	}
	c.report(d.Pos(), "函数", name, d.Doc)
}

// genDecl 检查类型与常量/变量声明。
func (c *checker) genDecl(d *ast.GenDecl) {
	for _, spec := range d.Specs {
		switch sp := spec.(type) {
		case *ast.TypeSpec:
			c.typeSpec(sp, d)
		case *ast.ValueSpec:
			c.valueSpec(sp, d)
		}
	}
}

// typeSpec 检查类型、接口方法与导出字段。
func (c *checker) typeSpec(sp *ast.TypeSpec, d *ast.GenDecl) {
	c.report(sp.Pos(), "类型", sp.Name.Name, firstNonNil(sp.Doc, d.Doc))

	if iface, ok := sp.Type.(*ast.InterfaceType); ok {
		for _, m := range iface.Methods.List {
			if len(m.Names) == 0 {
				continue
			}
			c.report(m.Pos(), "接口方法", m.Names[0].Name, m.Doc)
		}
	}
	if st, ok := sp.Type.(*ast.StructType); ok {
		c.structFields(st)
	}
}

// structFields 检查导出字段的注释。
func (c *checker) structFields(st *ast.StructType) {
	for _, field := range st.Fields.List {
		if len(field.Names) == 0 || !ast.IsExported(field.Names[0].Name) {
			continue
		}
		if field.Doc != nil || field.Comment != nil {
			continue
		}
		c.add(field.Pos(), "导出字段 %s 缺少注释", field.Names[0].Name)
	}
}

// valueSpec 检查包级导出的常量与变量。
func (c *checker) valueSpec(sp *ast.ValueSpec, d *ast.GenDecl) {
	for i, name := range sp.Names {
		if !ast.IsExported(name.Name) {
			continue
		}
		doc := sp.Doc
		if doc == nil && i == 0 {
			doc = d.Doc
		}
		c.report(name.Pos(), "常量/变量", name.Name, doc)
	}
}

// report 在注释缺失或过短时记录一条问题。
func (c *checker) report(pos token.Pos, kind, name string, doc *ast.CommentGroup) {
	if doc != nil && len(doc.List) >= c.minLines {
		return
	}
	c.add(pos, "%s %s 缺少注释", kind, name)
}

// add 记录一条问题。
func (c *checker) add(pos token.Pos, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	c.problems[c.dir] = append(c.problems[c.dir], c.fset.Position(pos).String()+": "+msg)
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
