// SPDX-FileCopyrightText: 2018-2026 caixw
//
// SPDX-License-Identifier: MIT

//go:build ignore

package main

import (
	"encoding/csv"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/issue9/errwrap"
	"github.com/issue9/source/codegen"
)

const (
	pkgName  = "problems"
	filename = "generated_problems.go"
)

func main() {
	resp, err := http.Get("https://www.iana.org/assignments/http-problem-types/http-problem-type-uris.csv")
	if err != nil {
		panic(err)
	}
	ianaReader := csv.NewReader(resp.Body)
	ianaRecords, err := ianaReader.ReadAll()
	if err != nil {
		panic(err)
	}

	buf := errwrap.NewBytesBuffer()
	buf.WString(codegen.FileHeader("web")).
		WString("package ").WString(pkgName).WString("\n\n").
		WString("import (\n").
		WString(" \"net/http\"\n\n").
		WString(" \"github.com/issue9/localeutil\"\n").
		WString(" )\n\n")

	kvs, err := getStatuses()
	if err != nil {
		panic(err)
	}

	ianaSize := 0

	// 将 iana 中的 ID 加入到 kvs
	for index := 2; index < len(ianaRecords); index++ {
		ianaSize++
		record := ianaRecords[index]
		index := strings.LastIndexByte(record[0], '#')
		id := record[0][index+1:]

		kvs = append(kvs, status{
			Name:    toCamel(id),
			Value:   id,
			Comment: record[3][1 : len(record[3])-1],
		})
	}

	makeID(buf, kvs, ianaSize)
	if err := makeInitProblems(buf, kvs, ianaRecords, ianaSize); err != nil {
		panic(err)
	}
	makeStatuses(buf, kvs, ianaSize)

	if err = codegen.Dump(filename, buf.Writer.Bytes(), fs.ModePerm); err != nil {
		panic(err)
	}
}

// 输出变量名以及对应的值
func makeID(buf *errwrap.BytesBuffer, kvs []status, ianaSize int) {
	buf.WString(`const AboutBlank = "about:blank"`).WString("\n\n")

	buf.WString("var(\n")
	buf.WString(`Empty = NewID("")`).WString("\n\n")

	for _, item := range kvs[:len(kvs)-ianaSize] {
		buf.Printf("%s=NewID(\"%s\") // %s\n", item.ID(), item.Value, item.Comment)
	}
	buf.WByte('\n')

	for _, item := range kvs[len(kvs)-ianaSize:] {
		buf.Printf("%s=NewID(\"%s\") // %s\n", item.Name, item.Value, item.Comment)
	}

	buf.WString(")\n\n")
}

// 生成 initProblems 方法
func makeInitProblems(buf *errwrap.BytesBuffer, kvs []status, ianaRecords [][]string, ianaSize int) error {
	buf.WString("func(p*Problems[T]) initProblems(){")

	// 标准状态码对应的 problem
	for _, item := range kvs[:len(kvs)-ianaSize] {
		status := "http." + item.Name

		s, err := strconv.Atoi(item.Value)
		if err != nil {
			return err
		}

		title := "localeutil.StringPhrase(\"" + http.StatusText(s) + "\")"

		buf.Printf(`p.add(&Item{Type:AboutBlank,ID:%s,Title:%s,Status:%s})`, item.ID(), title, status).WByte('\n')
	}

	buf.WByte('\n')

	// iana 的 problem
	for index := 2; index < len(ianaRecords); index++ {
		record := ianaRecords[index]

		index := strings.LastIndexByte(record[0], '#')
		id := record[0][index+1:]

		title := "localeutil.StringPhrase(\"" + record[1] + "\")"

		buf.Printf(`p.add(&Item{Type: "%s",ID:%s,Title:%s,Status:%s})`, record[0], toCamel(id), title, record[2]).WByte('\n')
	}

	buf.WString("}\n\n")

	return nil
}

// 生成 problemStatuses 变量
func makeStatuses(buf *errwrap.BytesBuffer, kvs []status, ianaSize int) {
	buf.WString("var problemStatuses=map[int]ID{\n")

	for _, item := range kvs[:len(kvs)-ianaSize] {
		buf.Printf("%s:%s,\n", "http."+item.Name, item.ID())
	}

	buf.WString("}\n\n")
}

func toCamel(s string) string {
	parts := strings.Split(s, "-")
	for i := range parts {
		if parts[i] == "" {
			continue
		}
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

// 从 net/http/status.go 获取所有的状态码
func getStatuses() ([]status, error) {
	path := filepath.Join(build.Default.GOROOT, "src", "net", "http", "status.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.AllErrors|parser.ParseComments)
	if err != nil {
		return nil, err
	}

	pairs := make([]status, 0, 100)

LOOP:
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}

		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)

			if !ok {
				continue LOOP
			}

			name := vs.Names[0].Name
			if name != "_" && !strings.HasPrefix(name, "Status") { // name 格式不正确
				continue LOOP
			}

			val, ok := vs.Values[0].(*ast.BasicLit)
			if !ok || val.Kind != token.INT { // value 不正确
				continue LOOP
			}

			v, err := strconv.Atoi(val.Value)
			if err != nil {
				return nil, err
			}

			if v < http.StatusBadRequest { // 400 以下的不需要
				continue
			}

			pairs = append(pairs, status{Name: name, Value: strconv.Itoa(v), Comment: strings.TrimSpace(vs.Comment.Text())})
		}
	}

	return pairs, nil
}

// status 状态的相关信息
type status struct {
	Name    string // 状态名称
	Value   string // 对应的值
	Comment string // 状态的描述信息
}

func (p status) ID() string { return p.Name[6:] }
