// Command i18n lists the messages of goda-rogue not translated yet into a
// language (rogue/lang/<language>.txt): the Japanese of each string
// literal said (say, sayf) or translated (tr, and s:tr() in the Vim
// script), and of each description
// (説明) of the built-in data (Shougo 2026-12-01: in the same catalog,
// not in the data, whose hash then stays), a line each, ready to be
// filled in after a tab. With -stale, the lines of the file the code and
// the data no longer say.
//
//	go run ./cmd/i18n [-lang en] [-stale]
package main

import (
	"bufio"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Shougo/goda-rogue.vim/rogue"
)

func main() {
	lang := flag.String("lang", "en", "the language (rogue/lang/<lang>.txt)")
	stale := flag.Bool("stale", false, "list the lines of the file the code no longer says")
	flag.Parse()
	keys, err := AllKeys(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	have, err := catalog(filepath.Join("rogue", "lang", *lang+".txt"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *stale {
		for _, k := range slices.Sorted(func(yield func(string) bool) {
			for k := range have {
				if !yield(k) {
					return
				}
			}
		}) {
			if !slices.Contains(keys, k) {
				fmt.Println(escape(k))
			}
		}
		return
	}
	n := 0
	for _, k := range keys {
		if _, ok := have[k]; !ok {
			fmt.Println(escape(k) + "\t")
			n++
		}
	}
	fmt.Fprintf(os.Stderr, "%d of %d messages not in %s\n", n, len(keys), *lang)
}

// keyArgs are the functions of the game that take a text to translate (a
// message, a format), and at which argument: say, sayf, tr, trf, phrase
// (a text of a table), end and setOver (the format of why the run is
// over), failChallenge and lostAlly (the same, of a challenge), allySay
// (what an ally does to an enemy).
var keyArgs = map[string]int{"say": 0, "sayf": 0, "tr": 0, "trf": 0, "phrase": 0, "end": 1, "setOver": 0, "allySay": 2, "failChallenge": 0, "lostAlly": 1}

// Keys returns the messages of the Go files of dir (not the tests): the
// string literals that the functions of keyArgs take, or the string
// constants they take, in the order they come, once each.
func Keys(dir string) ([]string, error) {
	fset := token.NewFileSet()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	var parsed []*ast.File
	consts := map[string]string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			return nil, err
		}
		parsed = append(parsed, f)
		addStringConsts(f, consts)
	}
	var keys []string
	for _, f := range parsed {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if s, ok := callKey(call, consts); ok && !slices.Contains(keys, s) {
					keys = append(keys, s)
				}
			}
			return true
		})
	}
	return keys, nil
}

// addStringConsts adds the string constants of f to consts, by name.
func addStringConsts(f *ast.File, consts map[string]string) {
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names[:min(len(vs.Names), len(vs.Values))] {
				if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if s, err := strconv.Unquote(lit.Value); err == nil {
						consts[name.Name] = s
					}
				}
			}
		}
	}
}

// callKey returns the text to translate that call takes, if it is of a
// function of keyArgs.
func callKey(call *ast.CallExpr, consts map[string]string) (string, bool) {
	name := ""
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		name = fn.Sel.Name
	case *ast.Ident:
		name = fn.Name
	}
	at, ok := keyArgs[name]
	if !ok || at >= len(call.Args) {
		return "", false
	}
	return argText(call.Args[at], consts)
}

// argText returns the string an argument is: a string literal, a string
// constant, or a typed constant made a string (string(CategoryWeapon)).
func argText(arg ast.Expr, consts map[string]string) (string, bool) {
	switch a := arg.(type) {
	case *ast.BasicLit:
		if a.Kind == token.STRING {
			s, err := strconv.Unquote(a.Value)
			return s, err == nil
		}
	case *ast.Ident:
		s, ok := consts[a.Name]
		return s, ok
	case *ast.CallExpr:
		if f, isIdent := a.Fun.(*ast.Ident); isIdent && f.Name == "string" && len(a.Args) == 1 {
			if id, isIdent := a.Args[0].(*ast.Ident); isIdent {
				s, ok := consts[id.Name]
				return s, ok
			}
		}
	}
	return "", false
}

// AllKeys returns the texts to translate of the repository root: of the
// Go code (Keys), of the data (DataKeys) and of the Vim script
// (VimKeys), once each.
func AllKeys(root string) ([]string, error) {
	keys, err := Keys(filepath.Join(root, "rogue"))
	if err != nil {
		return nil, err
	}
	data, err := DataKeys(filepath.Join(root, "rogue"))
	if err != nil {
		return nil, err
	}
	vim, err := VimKeys(filepath.Join(root, "autoload", "goda_rogue.vim"))
	if err != nil {
		return nil, err
	}
	for _, k := range append(data, vim...) {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

// vimTr is a call of s:tr() with a string in single quotes.
var vimTr = regexp.MustCompile(`s:tr\('((?:[^']|'')*)'\)`)

// VimKeys returns the texts the Vim script file path translates (s:tr()).
func VimKeys(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, m := range vimTr.FindAllStringSubmatch(string(b), -1) {
		k := strings.ReplaceAll(m[1], "''", "'")
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

// DataKeys returns the descriptions of the built-in data under dir
// (dungeons, problems): the column 説明 of a table (a header line from
// ID), and the value of a line 説明 (header.txt, a problem) or コースなし
// (header.txt), once each.
func DataKeys(dir string) ([]string, error) {
	var keys []string
	add := func(s string) {
		if s != "" && s != "-" && !slices.Contains(keys, s) {
			keys = append(keys, s)
		}
	}
	for _, sub := range []string{"dungeons", "problems"} {
		err := filepath.WalkDir(filepath.Join(dir, sub), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".txt") {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			col := -1
			for line := range strings.SplitSeq(string(b), "\n") {
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				fields := strings.Split(line, "\t")
				switch {
				case fields[0] == "ID":
					col = slices.Index(fields, "説明")
				case (fields[0] == "説明" || fields[0] == "コースなし") && len(fields) > 1:
					add(fields[1])
				case col >= 0 && col < len(fields):
					add(fields[col])
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// catalog reads the translations of the file path, as rogue/i18n.go does.
func catalog(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		ja, tr, ok := strings.Cut(line, "\t")
		if !ok || strings.HasPrefix(line, "#") || tr == "" {
			continue
		}
		c[rogue.UnescapeCatalog(ja)] = tr
	}
	return c, sc.Err()
}

func escape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`).Replace(s)
}
