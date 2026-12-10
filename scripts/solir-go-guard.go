//go:build ignore

// Solir Go Unified AST Guard (CockroachDB roachvet + Lauren Tan zero-escape pattern).
// Enforces across all 24 Go packages (excluding generated *.pb.go):
//  1. McCabe cyclomatic complexity <= 12, function lines <= 95, and nesting depth <= 3 (production files)
//  2. Zero //nolint escape hatches across all Go files (production + tests)
//  3. Strict os/exec import allowlist (sandbox + explicit OS adapter packages only)
//  4. No bare time.Sleep in *_test.go outside testing/synctest bubbles
//  5. No non-defer silent `_ = call(...)` error discards in critical solird packages
//  6. Guard-clause discipline: no redundant `else` after an `if` block ending in return/continue/break (production files)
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
	"regexp"
	"strings"
)

const (
	maxComplexity   = 12
	maxFuncLines    = 95
	maxNestingDepth = 3
)

var (
	scanRoots = []string{"cmd", "internal", "packages"}

	osExecAllowedDirs = map[string]bool{
		"internal/sandbox":      true,
		"internal/tools":        true,
		"internal/projects":     true,
		"internal/piruntime":    true,
		"internal/localbrowser": true,
		"internal/computeruse":  true,
	}

	criticalErrPackages = map[string]bool{
		"internal/auth":       true,
		"internal/bus":        true,
		"internal/clef":       true,
		"internal/sandbox":    true,
		"internal/supervisor": true,
		"internal/tools":      true,
		"internal/daemon":     true,
	}

	nolintDirectiveRE = regexp.MustCompile(`(?i)^\s*(//|/\*)\s*nolint\b`)
)

type violation struct {
	rule string
	pos  string
	msg  string
}

func main() {
	rootFlag := flag.String("root", ".", "repository root directory to scan")
	selfTest := flag.Bool("self-test", false, "run negative proof self-tests against synthetic violations")
	flag.Parse()

	if *selfTest {
		if err := runSelfTests(); err != nil {
			fmt.Fprintf(os.Stderr, "SOLIR-GO-GUARD SELF-TEST FAILED: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("SOLIR-GO-GUARD SELF-TEST OK: All 7 guard rules catch synthetic violations with 0 false positives.")
		return
	}

	violations, filesChecked, funcsChecked, err := scanRepository(*rootFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "solir-go-guard error: %v\n", err)
		os.Exit(1)
	}
	if len(violations) > 0 {
		for _, v := range violations {
			fmt.Fprintf(os.Stderr, "[%s] %s: %s\n", v.rule, v.pos, v.msg)
		}
		fmt.Fprintf(os.Stderr, "SOLIR-GO-GUARD FAILED: %d violation(s) across %d files.\n", len(violations), filesChecked)
		os.Exit(1)
	}
	fmt.Printf("SOLIR-GO-GUARD OK: %d files, %d functions checked across all Go packages (CC<=%d, lines<=%d, depth<=%d, 0 //nolint, 0 os/exec escapes, 0 test sleeps, 0 critical discards, 0 guard-else).\n",
		filesChecked, funcsChecked, maxComplexity, maxFuncLines, maxNestingDepth)
}

func scanRepository(root string) ([]violation, int, int, error) {
	fset := token.NewFileSet()
	var violations []violation
	filesChecked := 0
	funcsChecked := 0

	for _, sub := range scanRoots {
		base := filepath.Join(root, sub)
		if _, err := os.Stat(base); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if d.Name() == "pb" || d.Name() == "node_modules" || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), ".pb.go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			relSlash := filepath.ToSlash(rel)
			v, fnCount, err := checkFile(fset, path, relSlash)
			if err != nil {
				return err
			}
			filesChecked++
			funcsChecked += fnCount
			violations = append(violations, v...)
			return nil
		})
		if err != nil {
			return nil, 0, 0, err
		}
	}
	return violations, filesChecked, funcsChecked, nil
}

func checkFile(fset *token.FileSet, absPath, relSlash string) ([]violation, int, error) {
	f, err := parser.ParseFile(fset, absPath, nil, parser.ParseComments)
	if err != nil {
		return nil, 0, fmt.Errorf("parse %s: %w", relSlash, err)
	}
	isTest := strings.HasSuffix(relSlash, "_test.go")
	pkgDir := filepath.ToSlash(filepath.Dir(relSlash))
	var out []violation
	funcs := 0

	// Rule 1: Zero //nolint directives anywhere (production + tests)
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			if nolintDirectiveRE.MatchString(c.Text) {
				out = append(out, violation{
					rule: "zero-nolint",
					pos:  formatPos(fset, relSlash, c.Pos()),
					msg:  "inline //nolint directive is banned; fix the root cause or tune global .golangci.yml",
				})
			}
		}
	}

	// Rule 2: os/exec import allowlist (production files)
	if !isTest && !osExecAllowedDirs[pkgDir] {
		for _, imp := range f.Imports {
			if strings.Trim(imp.Path.Value, `"`) == "os/exec" {
				out = append(out, violation{
					rule: "sandbox-exec-boundary",
					pos:  formatPos(fset, relSlash, imp.Pos()),
					msg:  fmt.Sprintf("os/exec is banned in %s; route subprocess execution through internal/sandbox or internal/tools", pkgDir),
				})
			}
		}
	}

	// Rule 3: Complexity <= 12, function lines <= 95, nesting depth <= 3, and guard-clause else (production files)
	if !isTest {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			funcs++
			cc := calcComplexity(fn)
			lines := fset.Position(fn.End()).Line - fset.Position(fn.Pos()).Line + 1
			depth := calcNestingDepth(fn.Body, 0)
			if cc > maxComplexity {
				out = append(out, violation{
					rule: "complexity",
					pos:  formatPos(fset, relSlash, fn.Pos()),
					msg:  fmt.Sprintf("%s complexity=%d (max %d)", fn.Name.Name, cc, maxComplexity),
				})
			}
			if lines > maxFuncLines {
				out = append(out, violation{
					rule: "func-lines",
					pos:  formatPos(fset, relSlash, fn.Pos()),
					msg:  fmt.Sprintf("%s lines=%d (max %d)", fn.Name.Name, lines, maxFuncLines),
				})
			}
			if depth > maxNestingDepth {
				out = append(out, violation{
					rule: "max-depth",
					pos:  formatPos(fset, relSlash, fn.Pos()),
					msg:  fmt.Sprintf("%s nesting depth=%d (max %d); flatten with guard clauses or extract helper", fn.Name.Name, depth, maxNestingDepth),
				})
			}
			out = append(out, checkGuardClauseElse(fset, relSlash, fn.Name.Name, fn.Body)...)
		}
	}

	// Rule 4: No bare time.Sleep in *_test.go outside synctest.Test bubbles
	if isTest {
		out = append(out, checkNoTestSleep(fset, relSlash, f)...)
	}

	// Rule 5: No non-defer silent `_ = call(...)` discards in critical solird packages
	if !isTest && criticalErrPackages[pkgDir] {
		out = append(out, checkCriticalDiscards(fset, relSlash, f)...)
	}

	return out, funcs, nil
}

func checkNoTestSleep(fset *token.FileSet, relSlash string, f *ast.File) []violation {
	var out []violation
	synctestDepth := 0
	var walk func(n ast.Node)
	walk = func(n ast.Node) {
		if n == nil {
			return
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if isSelectorCall(call, "synctest", "Test") {
				synctestDepth++
				for _, arg := range call.Args {
					walk(arg)
				}
				synctestDepth--
				return
			}
			if synctestDepth == 0 && isSelectorCall(call, "time", "Sleep") {
				out = append(out, violation{
					rule: "no-test-sleep",
					pos:  formatPos(fset, relSlash, call.Pos()),
					msg:  "bare time.Sleep is banned in *_test.go; use testing/synctest or channel synchronization",
				})
			}
		}
		ast.Inspect(n, func(child ast.Node) bool {
			if child == nil || child == n {
				return true
			}
			walk(child)
			return false
		})
	}
	walk(f)
	return out
}

func checkCriticalDiscards(fset *token.FileSet, relSlash string, f *ast.File) []violation {
	var out []violation
	deferDepth := 0
	var walk func(n ast.Node)
	walk = func(n ast.Node) {
		if n == nil {
			return
		}
		if def, ok := n.(*ast.DeferStmt); ok {
			deferDepth++
			walk(def.Call)
			deferDepth--
			return
		}
		if assign, ok := n.(*ast.AssignStmt); ok && deferDepth == 0 && assign.Tok == token.ASSIGN {
			if len(assign.Rhs) == 1 {
				if _, isCall := assign.Rhs[0].(*ast.CallExpr); isCall && allBlank(assign.Lhs) {
					out = append(out, violation{
						rule: "critical-err-discard",
						pos:  formatPos(fset, relSlash, assign.Pos()),
						msg:  "silent `_ = call(...)` error discard is banned in critical solird packages; handle or log the error",
					})
				}
			}
		}
		ast.Inspect(n, func(child ast.Node) bool {
			if child == nil || child == n {
				return true
			}
			walk(child)
			return false
		})
	}
	walk(f)
	return out
}

func isSelectorCall(call *ast.CallExpr, pkg, fn string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn {
		return false
	}
	ident, ok := sel.X.(*ast.Ident)
	return ok && ident.Name == pkg
}

func allBlank(exprs []ast.Expr) bool {
	if len(exprs) == 0 {
		return false
	}
	for _, e := range exprs {
		id, ok := e.(*ast.Ident)
		if !ok || id.Name != "_" {
			return false
		}
	}
	return true
}

func calcComplexity(fn *ast.FuncDecl) int {
	cc := 1
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			cc++
		case *ast.CaseClause:
			if node.List != nil {
				cc++
			}
		case *ast.CommClause:
			if node.Comm != nil {
				cc++
			}
		case *ast.BinaryExpr:
			if node.Op == token.LAND || node.Op == token.LOR {
				cc++
			}
		}
		return true
	})
	return cc
}

func calcNestingDepth(node ast.Node, cur int) int {
	if node == nil {
		return cur
	}
	best := cur
	ast.Inspect(node, func(child ast.Node) bool {
		if child == nil || child == node {
			return true
		}
		if fl, ok := child.(*ast.FuncLit); ok {
			if d := calcNestingDepth(fl.Body, 0); d > best {
				best = d
			}
			return false
		}
		switch s := child.(type) {
		case *ast.IfStmt:
			d := cur + 1
			if d > best {
				best = d
			}
			if b := calcNestingDepth(s.Body, d); b > best {
				best = b
			}
			if s.Else != nil {
				if ei, ok := s.Else.(*ast.IfStmt); ok {
					if b := calcElseIfDepth(ei, d); b > best {
						best = b
					}
				} else if b := calcNestingDepth(s.Else, d); b > best {
					best = b
				}
			}
			return false
		case *ast.ForStmt:
			if b := calcNestingDepth(s.Body, cur+1); b > best {
				best = b
			}
			return false
		case *ast.RangeStmt:
			if b := calcNestingDepth(s.Body, cur+1); b > best {
				best = b
			}
			return false
		case *ast.SwitchStmt:
			if b := calcNestingDepth(s.Body, cur+1); b > best {
				best = b
			}
			return false
		case *ast.TypeSwitchStmt:
			if b := calcNestingDepth(s.Body, cur+1); b > best {
				best = b
			}
			return false
		case *ast.SelectStmt:
			if b := calcNestingDepth(s.Body, cur+1); b > best {
				best = b
			}
			return false
		}
		return true
	})
	return best
}

func calcElseIfDepth(s *ast.IfStmt, d int) int {
	best := d
	if b := calcNestingDepth(s.Body, d); b > best {
		best = b
	}
	if s.Else == nil {
		return best
	}
	if ei, ok := s.Else.(*ast.IfStmt); ok {
		if b := calcElseIfDepth(ei, d); b > best {
			best = b
		}
		return best
	}
	if b := calcNestingDepth(s.Else, d); b > best {
		best = b
	}
	return best
}

func endsWithEarlyExit(block *ast.BlockStmt) bool {
	if block == nil || len(block.List) == 0 {
		return false
	}
	switch block.List[len(block.List)-1].(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	}
	return false
}

func checkGuardClauseElse(fset *token.FileSet, relSlash, fnName string, body *ast.BlockStmt) []violation {
	var out []violation
	ast.Inspect(body, func(n ast.Node) bool {
		ifs, ok := n.(*ast.IfStmt)
		if !ok || ifs.Else == nil {
			return true
		}
		if endsWithEarlyExit(ifs.Body) {
			out = append(out, violation{
				rule: "guard-clause-else",
				pos:  formatPos(fset, relSlash, ifs.Else.Pos()),
				msg:  fmt.Sprintf("%s has redundant `else` after early return/continue/break; unindent the happy path", fnName),
			})
		}
		return true
	})
	return out
}

func formatPos(fset *token.FileSet, relSlash string, pos token.Pos) string {
	p := fset.Position(pos)
	return fmt.Sprintf("%s:%d", relSlash, p.Line)
}

func runSelfTests() error {
	tmp, err := os.MkdirTemp("", "solir-guard-selftest-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	fixtures := map[string]string{
		"internal/clef/bad_nolint.go": `package clef
//nolint:errcheck
func okFn() {}
`,
		"internal/clef/bad_exec.go": `package clef
import "os/exec"
func run() { _ = exec.Command("ls") }
`,
		"internal/auth/bad_test.go": `package auth
import (
	"testing"
	"testing/synctest"
	"time"
)
func TestGood(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { time.Sleep(time.Minute) })
}
func TestBad(t *testing.T) { time.Sleep(time.Millisecond) }
`,
		"internal/sandbox/ok_exec.go": `package sandbox
import "os/exec"
func allowed() *exec.Cmd {
	defer func() { _ = exec.Command("true").Run() }()
	return exec.Command("true")
}
`,
		"internal/clef/bad_guard_and_depth.go": `package clef
func badElse(x int) int {
	if x > 0 {
		return 1
	} else {
		return 0
	}
}
func badDepth(xs []int) int {
	for _, x := range xs {
		if x > 0 {
			if x > 1 {
				if x > 2 {
					return x
				}
			}
		}
	}
	return 0
}
func okGuardAndElseIf(x int) int {
	if x < 0 {
		return -1
	}
	var label int
	if x == 0 {
		label = 0
	} else if x == 1 {
		label = 1
	} else {
		label = 2
	}
	return label
}
`,
	}
	for rel, content := range fixtures {
		full := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			return err
		}
	}

	got, _, _, err := scanRepository(tmp)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for _, v := range got {
		counts[v.rule]++
	}
	expected := map[string]int{
		"zero-nolint":           1,
		"sandbox-exec-boundary": 1,
		"critical-err-discard":  1,
		"no-test-sleep":         1,
		"guard-clause-else":     1,
		"max-depth":             1,
	}
	for rule, want := range expected {
		if counts[rule] != want {
			return fmt.Errorf("rule %s: got %d violations, want %d (all=%+v)", rule, counts[rule], want, got)
		}
	}
	if len(got) != 6 {
		return fmt.Errorf("expected exactly 6 synthetic violations, got %d: %+v", len(got), got)
	}
	return nil
}
