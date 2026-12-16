// SPDX-License-Identifier: Apache-2.0
// Copyright © 2025 The Happy Authors

package logging

import (
	_ "embed"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"

	"github.com/happy-sdk/happy/tools/happyvet/internal/analysisinternal"
	"github.com/happy-sdk/happy/tools/happyvet/internal/typesinternal"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

//go:embed doc.go
var doc string

var MustExtractDoc = analysisinternal.MustExtractDoc

var Analyzer = &analysis.Analyzer{
	Name:     "happy_logging",
	Doc:      analysisinternal.MustExtractDoc(doc, "logging"),
	URL:      "https://pkg.go.dev/github.com/happy-sdk/happy/tools/happyvet/passes/logging",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

var stringType = types.Universe.Lookup("string").Type()

// A position describes what is expected to appear in an argument position.
type position int

const (
	// key is an argument position that should hold a string key or an Attr.
	key position = iota
	// value is an argument position that should hold a value.
	value
	// unknown represents that we do not know if position should hold a key or a value.
	unknown
)

func run(pass *analysis.Pass) (any, error) {
	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	nodeFilter := []ast.Node{
		(*ast.CallExpr)(nil),
	}
	inspect.Preorder(nodeFilter, func(node ast.Node) {
		call := node.(*ast.CallExpr)
		fn := typeutil.StaticCallee(pass.TypesInfo, call)
		if fn == nil {
			return // not a static call
		}
		if call.Ellipsis != token.NoPos {
			return // skip calls with "..." args
		}
		skipArgs, ok := kvFuncSkipArgs(pass, call, fn)
		if !ok {
			// Not a logger function that takes key-value pairs.
			return
		}

		if isMethodExpr(pass.TypesInfo, call) {
			// Call is to a method value. Skip the first argument.
			skipArgs++
		}
		if len(call.Args) <= skipArgs {
			// Too few args; perhaps there are no k-v pairs.
			return
		}

		// Check this call.
		// The first position should hold a key.
		pos := key
		var badKeyArg ast.Expr // tracks the most recent bad key argument
		for _, arg := range call.Args[skipArgs:] {
			t := pass.TypesInfo.Types[arg].Type
			switch pos {
			case key:
				// Expect a string key or a complete slog.Attr (which,
				// unlike a bare key, is self-contained and doesn't open a
				// value slot: matches slog's own argsToAttr behavior,
				// where an Attr is only special-cased where a key is
				// expected, never as a value).
				if t == stringType {
					pos = value
					badKeyArg = nil // reset since we found a good key
				} else if isSlogAttr(t) {
					badKeyArg = nil
					// pos stays at key: this argument was self-contained.
				} else if types.IsInterface(t) && types.AssignableTo(stringType, t) {
					// Could be a string, treat as unknown
					pos = unknown
				} else {
					// Definitely not a valid key, but continue processing
					badKeyArg = arg
					pos = value
				}

			case value:
				// Check if this value is orphaned due to a bad key
				if badKeyArg != nil {
					pass.ReportRangef(arg, "%s arg %q should be a string (previous arg %q cannot be a key)",
						shortName(fn), analysisinternal.Format(pass.Fset, arg), analysisinternal.Format(pass.Fset, badKeyArg))
					return
				}
				// Normal value, anything can appear here
				pos = key

			case unknown:
				if t != stringType && !types.IsInterface(t) {
					// This argument is definitely not a key, so treat it as a value
					pos = key
				}
				// If it could still be a string, remain in unknown state
			}
		}
		if pos == value {
			if badKeyArg == nil {
				pass.ReportRangef(call, "call to %s missing a final value", shortName(fn))
			} else {
				pass.ReportRangef(call, "call to %s has a missing or misplaced value", shortName(fn))
			}
		}
	})
	return nil, nil
}

// shortName returns a name for the function that is shorter than FullName.
func shortName(fn *types.Func) string {
	var r string
	if recv := fn.Type().(*types.Signature).Recv(); recv != nil {
		if _, named := typesinternal.ReceiverNamed(recv); named != nil {
			r = named.Obj().Name()
		} else {
			r = recv.Type().String() // anon struct/interface
		}
		r += "."
	}
	return fmt.Sprintf("%s.%s%s", fn.Pkg().Path(), r, fn.Name())
}

// kvFuncSkipArgs checks if fn is a logging function that takes ...any for
// key-value pairs.
//
// pkg/logging.Logger embeds *slog.Logger and does not define its own
// Debug/Info/Warn/Error/Log/etc methods -- they are promoted from the
// embedded *slog.Logger. typeutil.StaticCallee resolves a call like
// logger.Info(...) to (*slog.Logger).Info, whose declaring package is
// log/slog, not pkg/logging -- so fn.Pkg() alone can never match a call
// through a promoted method. To handle that, this first checks the
// statically-written receiver type of the call (via the call's
// types.Selection, which reports the type of x in x.f as written, e.g.
// *pkg/logging.Logger, regardless of which embedded type actually declares
// f) before falling back to fn's own declaring package for calls that
// aren't a promoted-method selector (e.g. a direct call to a
// pkg/logging-declared method, or a method value/expression).
func kvFuncSkipArgs(pass *analysis.Pass, call *ast.CallExpr, fn *types.Func) (int, bool) {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		if selection := pass.TypesInfo.Selections[sel]; selection != nil {
			if recvName, ok := loggingOnPath(selection); ok {
				if skip, ok := kvFuncs[recvName][fn.Name()]; ok {
					return skip, true
				}
				if fp := fn.Pkg(); recvName == "Logger" && fp != nil && isHappyLoggingPkg(fp.Path()) {
					if skip, ok := pairMethodSkipArgs(fn); ok {
						return skip, true
					}
				}
			}
		}
	}

	pkg := fn.Pkg()
	if pkg == nil || !isHappyLoggingPkg(pkg.Path()) {
		return 0, false
	}

	var recvName string
	if recv := fn.Type().(*types.Signature).Recv(); recv != nil {
		_, named := typesinternal.ReceiverNamed(recv)
		if named == nil {
			return 0, false // anon struct/interface
		}
		recvName = named.Obj().Name()
	}
	if skip, ok := kvFuncs[recvName][fn.Name()]; ok {
		return skip, true
	}
	if recvName == "Logger" {
		return pairMethodSkipArgs(fn)
	}
	return 0, false
}

// pairMethodSkipArgs derives the number of leading arguments of a method
// declared by pkg/logging itself that takes key-value pairs, from its
// signature: (msg string, args ...any) skips 1 and
// (ctx context.Context, msg string, args ...any) skips 2. New level methods
// are therefore covered without touching kvFuncs.
func pairMethodSkipArgs(fn *types.Func) (int, bool) {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || !sig.Variadic() {
		return 0, false
	}
	params := sig.Params()
	n := params.Len()
	if n < 2 || n > 3 {
		return 0, false
	}
	last, ok := params.At(n - 1).Type().(*types.Slice)
	if !ok {
		return 0, false
	}
	if iface, ok := last.Elem().Underlying().(*types.Interface); !ok || !iface.Empty() {
		return 0, false
	}
	if !types.Identical(params.At(n-2).Type(), stringType) {
		return 0, false
	}
	if n == 3 {
		pkgPath, name, ok := namedRecv(params.At(0).Type())
		if !ok || pkgPath != "context" || name != "Context" {
			return 0, false
		}
	}
	return n - 1, true
}

// loggingOnPath reports the name of the pkg/logging type that the selection
// goes through: the statically written receiver, or any struct embedded along
// the promotion path (by value or pointer, at any depth).
func loggingOnPath(sel *types.Selection) (string, bool) {
	t := sel.Recv()
	path := sel.Index()
	for i := 0; ; i++ {
		if pkgPath, name, ok := namedRecv(t); ok && isHappyLoggingPkg(pkgPath) {
			return name, true
		}
		if i >= len(path)-1 {
			return "", false
		}
		if ptr, ok := t.Underlying().(*types.Pointer); ok {
			t = ptr.Elem()
		}
		st, ok := t.Underlying().(*types.Struct)
		if !ok || path[i] >= st.NumFields() {
			return "", false
		}
		t = st.Field(path[i]).Type()
	}
}

// isHappyLoggingPkg accepts both the real package path and test module
// paths used by analysistest fixtures.
func isHappyLoggingPkg(pkgPath string) bool {
	return pkgPath == "github.com/happy-sdk/happy/pkg/logging" || pkgPath == "happy/pkg/logging"
}

// namedRecv reports the package path and type name of t, the statically
// written receiver type of a selection (see types.Selection.Recv),
// unwrapping a pointer if present.
func namedRecv(t types.Type) (pkgPath, name string, ok bool) {
	if ptr, isPtr := t.(*types.Pointer); isPtr {
		t = ptr.Elem()
	}
	named, isNamed := t.(*types.Named)
	if !isNamed {
		return "", "", false
	}
	pkg := named.Obj().Pkg()
	if pkg == nil {
		return "", "", false
	}
	return pkg.Path(), named.Obj().Name(), true
}

// isSlogAttr reports whether t is log/slog.Attr.
func isSlogAttr(t types.Type) bool {
	pkgPath, name, ok := namedRecv(t)
	return ok && pkgPath == "log/slog" && name == "Attr"
}

// kvFuncs defines functions/methods in github.com/happy-sdk/happy/pkg/logging that take ...any for key-value pairs.
var kvFuncs = map[string]map[string]int{
	"Logger": {
		"Debug":        1,
		"Info":         1,
		"Warn":         1,
		"Error":        1,
		"DebugContext": 2,
		"InfoContext":  2,
		"WarnContext":  2,
		"ErrorContext": 2,
		"Log":          3,
		"With":         0,
	},
}

func isMethodExpr(info *types.Info, c *ast.CallExpr) bool {
	s, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	sel := info.Selections[s]
	return sel != nil && sel.Kind() == types.MethodExpr
}
