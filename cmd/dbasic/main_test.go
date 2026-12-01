package main

import (
	"flag"
	"reflect"
	"testing"

	"github.com/zditech/dbasic/pkg/lexer"
	"github.com/zditech/dbasic/pkg/parser"
)

func newFlags() *flag.FlagSet {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.Bool("w", false, "")
	fs.Bool("l", false, "")
	fs.Bool("offline", false, "")
	fs.String("o", "", "")
	fs.String("target", "", "")
	return fs
}

// Flags and file names may be given in either order, and a flag that takes
// a value keeps the argument after it.
func TestSplitArgs(t *testing.T) {
	cases := []struct {
		args         []string
		flags, files []string
	}{
		{[]string{"a.dbas", "-w"}, []string{"-w"}, []string{"a.dbas"}},
		{[]string{"-w", "a.dbas", "b.dbas"}, []string{"-w"}, []string{"a.dbas", "b.dbas"}},
		{[]string{"-o", "out", "a.dbas"}, []string{"-o", "out"}, []string{"a.dbas"}},
		{[]string{"a.dbas", "--target", "windows/amd64", "--offline"}, []string{"--target", "windows/amd64", "--offline"}, []string{"a.dbas"}},
		{[]string{"-o=out", "a.dbas"}, []string{"-o=out"}, []string{"a.dbas"}},
		{[]string{"a.dbas"}, nil, []string{"a.dbas"}},
	}
	for _, c := range cases {
		flags, files := splitArgs(newFlags(), c.args)
		if !reflect.DeepEqual(flags, c.flags) || !reflect.DeepEqual(files, c.files) {
			t.Errorf("splitArgs(%q) = %q, %q; want %q, %q", c.args, flags, files, c.flags, c.files)
		}
	}
}

// IMPORT "path@version" requests are collected for `go get`, in order.
func TestModulePins(t *testing.T) {
	src := "IMPORT \"fmt\"\nIMPORT \"github.com/a/b@v1.2.3\" AS b\nIMPORT \"example.com/c/d@v0.0.0-20250101000000-abcdefabcdef\"\nSUB Main()\nEND SUB\n"
	program := parser.New(lexer.New(src)).ParseProgram()
	got := modulePins(program)
	want := []string{"github.com/a/b@v1.2.3", "example.com/c/d@v0.0.0-20250101000000-abcdefabcdef"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("modulePins = %q, want %q", got, want)
	}
}
