package compiler

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/jsnum"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	"github.com/microsoft/TypeScript/tsc/internal/parser"
)

type SoundEmit struct {
	JavaScript map[string]string
	Identity   [sha256.Size]byte
	Proofs     []SoundProof
}

type SoundProof struct {
	File     string
	Site     int
	Goal     string
	Premises []int
}

func (p *Program) EmitChecked(ctx context.Context) (*SoundEmit, error) {
	js := make(map[string]string)
	var mu sync.Mutex
	result := p.Emit(ctx, EmitOptions{
		EmitOnly: EmitOnlyJs,
		WriteFile: func(name, text string, _ *WriteFileData) error {
			mu.Lock()
			defer mu.Unlock()
			if _, exists := js[name]; exists {
				return fmt.Errorf("duplicate output %s", name)
			}
			js[name] = text
			return nil
		},
	})
	if result == nil || result.EmitSkipped || len(result.Diagnostics) != 0 {
		return nil, errors.New("incomplete JavaScript emit")
	}
	return p.CheckSoundEmit(ctx, js)
}

func (p *Program) CheckSoundEmit(ctx context.Context, outputs map[string]string) (*SoundEmit, error) {
	opts := p.Options()
	if !opts.Sound.IsTrue() || opts.GetEmitScriptTarget() != core.ScriptTargetES2022 ||
		opts.GetEmitModuleKind() != core.ModuleKindES2022 || opts.NoCheck.IsTrue() || opts.ListFilesOnly.IsTrue() ||
		opts.SkipLibCheck.IsTrue() || opts.SkipDefaultLibCheck.IsTrue() || opts.EmitBOM.IsTrue() || len(outputs) == 0 {
		return nil, errors.New("expected a complete sound ES2022 module build")
	}
	if ds := GetDiagnosticsOfAnyProgram(ctx, p, nil, false, p.GetBindDiagnostics, p.GetSemanticDiagnostics); len(ds) != 0 {
		return nil, fmt.Errorf("source diagnostics: %v", ds[0])
	}
	if ds := p.SoundAssumptions(); len(ds) != 0 {
		return nil, fmt.Errorf("%s:%d: external assumption: %v", ds[0].File().FileName(), ds[0].Pos(), ds[0])
	}
	options, err := json.Marshal(opts, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	digest := sha256.New()
	fmt.Fprintf(digest, "erasure:6:%x\n", sha256.Sum256(options))
	result := &SoundEmit{JavaScript: make(map[string]string)}
	for _, file := range p.SourceFiles() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		path := file.FileName()
		fmt.Fprintf(digest, "%q:%x\n", path, sha256.Sum256([]byte(file.Text())))
		if p.IsSourceFileDefaultLibrary(file.Path()) {
			continue
		}
		if !strings.HasSuffix(path, ".ts") || file.ScriptKind != core.ScriptKindTS {
			return nil, fmt.Errorf("%s: unsupported source", path)
		}
		for _, spec := range file.Imports() {
			mod := p.GetResolvedModuleFromModuleSpecifier(file, spec)
			name, ok := strings.CutPrefix(spec.Text(), "./")
			if !ok || !strings.HasSuffix(name, ".js") || strings.ContainsAny(name, `/\%?#`) ||
				mod == nil || mod.ResolvedFileName != path[:strings.LastIndex(path, "/")+1]+strings.TrimSuffix(name, ".js")+".ts" {
				return nil, fmt.Errorf("%s: unsupported dependency %q", path, spec.Text())
			}
		}
		name := strings.TrimSuffix(path, ".ts") + ".js"
		text, ok := outputs[name]
		if !ok {
			return nil, fmt.Errorf("missing output %s", name)
		}
		js := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: name}, text, core.ScriptKindJS)
		if len(js.Diagnostics()) != 0 {
			return nil, fmt.Errorf("%s: invalid JavaScript", name)
		}
		source, err := runtimeTree(file, true)
		if err != nil {
			return nil, err
		}
		target, err := runtimeTree(js, false)
		if err != nil {
			return nil, err
		}
		if !slices.Equal(source, target) {
			return nil, fmt.Errorf("%s: changed runtime operations", name)
		}
		check, release := p.GetTypeCheckerForFileExclusive(ctx, file)
		proofs, err := checkRefinements(check, file)
		release()
		if err != nil {
			return nil, err
		}
		for _, proof := range proofs {
			fmt.Fprintf(digest, "%d:%q:%v\n", proof.Site, proof.Goal, proof.Premises)
		}
		result.Proofs = append(result.Proofs, proofs...)
		fmt.Fprintf(digest, "%q:%x\n", name, sha256.Sum256([]byte(text)))
		result.JavaScript[name] = text
	}
	if len(result.JavaScript) != len(outputs) {
		return nil, errors.New("unexpected output")
	}
	copy(result.Identity[:], digest.Sum(nil))
	return result, nil
}

func (p *Program) ReplaySoundEmit(ctx context.Context, evidence SoundEmit) error {
	replay, err := p.CheckSoundEmit(ctx, evidence.JavaScript)
	if err != nil {
		return err
	}
	if replay.Identity != evidence.Identity || !slices.EqualFunc(replay.Proofs, evidence.Proofs, func(a, b SoundProof) bool {
		return a.File == b.File && a.Site == b.Site && a.Goal == b.Goal && slices.Equal(a.Premises, b.Premises)
	}) {
		return errors.New("stale output or changed inputs")
	}
	return nil
}

func proofBinding(c *checker.Checker, n *ast.Node) *ast.Node {
	if n != nil && ast.IsIdentifier(n) {
		if sym := c.GetSymbolAtLocation(n); sym != nil {
			return sym.ValueDeclaration
		}
	}
	return nil
}

func lengthProof(c *checker.Checker, arg, xs *ast.Node) []int {
	if xs == nil {
		return nil
	}
	x := proofBinding(c, arg)
	if ast.IsVariableDeclaration(xs) && xs.Initializer() != nil && ast.IsCallExpression(xs.Initializer()) {
		if a, b, ok := pairProducer(c, xs.Initializer(), "append", "concat"); ok && provesSum(c, arg, a, b) {
			return []int{xs.Initializer().Pos(), a.Pos(), b.Pos(), arg.Pos()}
		}
	}
	if ast.IsBindingElement(xs) && ast.IsArrayBindingPattern(xs.Parent) {
		pair, decl := xs.Parent.Elements(), xs.Parent.Parent
		if len(pair) == 2 && pair[0].Initializer() == nil && pair[1].Initializer() == nil &&
			ast.IsVariableDeclaration(decl) && decl.Initializer() != nil && ast.IsCallExpression(decl.Initializer()) {
			call := decl.Initializer()
			if _, _, ok := pairProducer(c, call, "length", "packet"); ok && pair[0] == x && pair[1] == xs {
				return []int{call.Pos(), x.Pos(), xs.Pos()}
			}
			if data, k, ok := pairProducer(c, call, "split", "parts"); ok && data != nil && k != nil {
				if pair[0] == xs && k == x {
					return []int{call.Pos(), k.Pos(), xs.Pos()}
				}
				if b := arg; pair[1] == xs && ast.IsBinaryExpression(b) && b.AsBinaryExpression().OperatorToken.Kind == ast.KindMinusToken {
					diff := b.AsBinaryExpression()
					if ast.IsPropertyAccessExpression(diff.Left) && diff.Left.Name().Text() == "length" &&
						proofBinding(c, diff.Left.Expression()) == data && proofBinding(c, diff.Right) == k {
						return []int{call.Pos(), data.Pos(), k.Pos(), xs.Pos(), arg.Pos()}
					}
				}
			}
		}
	}
	expr := arg
	if x != nil && ast.IsVariableDeclaration(x) {
		expr = x.Initializer()
	}
	if expr != nil && ast.IsPropertyAccessExpression(expr) && expr.Name().Text() == "length" && proofBinding(c, expr.Expression()) == xs {
		return []int{xs.Pos(), expr.Pos()}
	}
	if x != nil && ast.IsParameterDeclaration(x) && ast.IsParameterDeclaration(xs) && xs.Parent == x.Parent {
		if req, _, _ := strings.Cut(checker.SoundRequirement(x), "; returns "); req == "length "+xs.Name().Text() {
			return []int{xs.Pos(), x.Pos()}
		}
	}
	return nil
}

func guardProof(c *checker.Checker, site, arg, seq *ast.Node, goal string) []int {
	arg = ast.SkipParentheses(arg)
	x, xs := proofBinding(c, arg), proofBinding(c, seq)
	if goal == "dense" {
		return densityProof(c, x)
	}
	if goal == "append" && x != nil && xs != nil {
		for child := site; child.Parent != nil && !ast.IsFunctionLike(child.Parent); child = child.Parent {
			parent := child.Parent
			if !ast.IsIfStatement(parent) || parent.AsIfStatement().ThenStatement != child || !ast.IsBinaryExpression(parent.Expression()) {
				continue
			}
			guard := parent.Expression().AsBinaryExpression()
			if guard.OperatorToken.Kind == ast.KindLessThanEqualsToken && ast.IsNumericLiteral(guard.Right) &&
				guard.Right.Text() == "4294967295" && provesSum(c, guard.Left, xs, x) {
				return []int{xs.Pos(), x.Pos(), guard.Left.Pos(), guard.Right.Pos()}
			}
		}
		return nil
	}
	if ast.IsNumericLiteral(arg) {
		v := jsnum.FromString(arg.Text())
		if v.IsInf() || v.IsNaN() {
			return nil
		}
		whole := v >= 0 && v <= jsnum.MaxSafeInteger && jsnum.Number(int64(v)) == v
		if goal == "finite" || goal == "finite nonzero" && v != 0 || goal == "integer" && whole ||
			goal == "split" && v == 0 && xs != nil {
			return []int{arg.Pos()}
		}
		if whole && seq != nil && ast.IsStringLiteral(seq) {
			size := jsnum.Number(core.UTF16Len(seq.Text()))
			if goal == "index" && v < size || goal == "split" && v <= size || goal == "length" && v == size {
				return []int{seq.Pos(), arg.Pos()}
			}
		}
		return nil
	}
	if goal == "length" || goal == "split" {
		if proof := lengthProof(c, arg, xs); proof != nil {
			return proof
		}
	}
	var shift ast.Kind
	var last []int
	if xs != nil && ast.IsBinaryExpression(arg) {
		b := arg.AsBinaryExpression()
		if ast.IsNumericLiteral(b.Right) && b.Right.Text() == "1" &&
			(b.OperatorToken.Kind == ast.KindMinusToken || b.OperatorToken.Kind == ast.KindPlusToken) {
			x, shift = proofBinding(c, b.Left), b.OperatorToken.Kind
			if shift == ast.KindMinusToken {
				last = lengthProof(c, b.Left, xs)
			}
		}
	}
	if x == nil && last == nil || seq != nil && xs == nil {
		return nil
	}
	if shift == 0 && ast.IsParameterDeclaration(x) {
		req, _, _ := strings.Cut(checker.SoundRequirement(x), "; returns ")
		if req == goal || xs != nil && ast.IsParameterDeclaration(xs) && xs.Parent == x.Parent && req == goal+" "+xs.Name().Text() {
			return []int{x.Pos()}
		}
	}
	var premises []int
	const (
		finite = 1 << iota
		nonzero
		integer
		lower
		upper
		strict
		inRange = integer | lower | upper
	)
	budget := 128
	var assume func(*ast.Node) int
	assume = func(node *ast.Node) int {
		budget--
		if budget < 0 {
			return 0
		}
		node = ast.SkipParentheses(node)
		prove := func(bits int) int {
			premises = append(premises, node.Pos())
			return bits
		}
		if x != nil && ast.IsCallExpression(node) && len(node.Arguments()) == 1 && proofBinding(c, node.Arguments()[0]) == x {
			test := node.Expression()
			if ast.IsPropertyAccessExpression(test) && ast.IsIdentifier(test.Expression()) &&
				c.GetSymbolAtLocation(test.Expression()) == c.GetGlobalSymbol("Number", ast.SymbolFlagsValue, nil) {
				switch test.Name().Text() {
				case "isSafeInteger":
					return prove(integer | finite)
				case "isFinite":
					return prove(finite)
				}
			}
		}
		if !ast.IsBinaryExpression(node) {
			return 0
		}
		b := node.AsBinaryExpression()
		op := b.OperatorToken.Kind
		if op == ast.KindAmpersandAmpersandToken {
			return assume(b.Left) | assume(b.Right)
		}
		if op == ast.KindBarBarToken {
			return assume(b.Left) & assume(b.Right)
		}
		if last != nil {
			if op == ast.KindGreaterThanToken && ast.IsNumericLiteral(b.Right) && b.Right.Text() == "0" {
				if evidence := lengthProof(c, b.Left, xs); evidence != nil {
					premises = append(premises, last...)
					premises = append(premises, evidence...)
					return prove(inRange | nonzero)
				}
			}
			return 0
		}
		if ast.IsNumericLiteral(b.Left) && b.Left.Text() == "0" && proofBinding(c, b.Right) == x &&
			(op == ast.KindLessThanToken || op == ast.KindLessThanEqualsToken) {
			return prove(core.IfElse(op == ast.KindLessThanToken, lower|nonzero, lower))
		}
		if proofBinding(c, b.Left) != x {
			return 0
		}
		if ast.IsNumericLiteral(b.Right) && b.Right.Text() == "0" {
			switch op {
			case ast.KindGreaterThanToken:
				return prove(lower | nonzero)
			case ast.KindGreaterThanEqualsToken:
				return prove(lower)
			case ast.KindLessThanToken, ast.KindExclamationEqualsEqualsToken:
				return prove(nonzero)
			}
		} else if proof := lengthProof(c, b.Right, xs); proof != nil && (op == ast.KindLessThanToken || op == ast.KindLessThanEqualsToken) {
			premises = append(premises, proof...)
			return prove(core.IfElse(op == ast.KindLessThanToken, upper|strict, upper))
		}
		return 0
	}
	facts := 0
	for child := site; child.Parent != nil && !ast.IsFunctionLike(child.Parent); child = child.Parent {
		if parent := child.Parent; ast.IsIfStatement(parent) && parent.AsIfStatement().ThenStatement == child {
			facts |= assume(parent.Expression())
		}
	}
	if budget < 0 {
		return nil
	}
	if shift != 0 {
		if facts&inRange == inRange && (shift == ast.KindMinusToken && facts&nonzero != 0 && (goal == "index" || goal == "split") ||
			shift == ast.KindPlusToken && facts&strict != 0 && goal == "split") {
			return append(premises, arg.Pos())
		}
		return nil
	}
	if goal == "finite" && facts&finite != 0 || goal == "finite nonzero" && facts&(finite|nonzero) == finite|nonzero ||
		goal == "integer" && facts&integer != 0 || facts&inRange == inRange && (goal == "split" || goal == "index" && facts&strict != 0) {
		return premises
	}
	return nil
}

func provesSum(c *checker.Checker, expr, a, b *ast.Node) bool {
	if !ast.IsBinaryExpression(expr) || a == nil || b == nil {
		return false
	}
	sum := expr.AsBinaryExpression()
	if sum.OperatorToken.Kind != ast.KindPlusToken || !ast.IsPropertyAccessExpression(sum.Left) || sum.Left.Name().Text() != "length" ||
		!ast.IsPropertyAccessExpression(sum.Right) || sum.Right.Name().Text() != "length" {
		return false
	}
	left, right := proofBinding(c, sum.Left.Expression()), proofBinding(c, sum.Right.Expression())
	return left == a && right == b || left == b && right == a
}

func frozenPayload(c *checker.Checker, expr *ast.Node) *ast.Node {
	if expr == nil || !ast.IsCallExpression(expr) || len(expr.Arguments()) != 1 {
		return nil
	}
	callee := expr.Expression()
	if !ast.IsPropertyAccessExpression(callee) || callee.Name().Text() != "freeze" || !ast.IsIdentifier(callee.Expression()) ||
		c.GetSymbolAtLocation(callee.Expression()) != c.GetGlobalSymbol("Object", ast.SymbolFlagsValue, nil) {
		return nil
	}
	return expr.Arguments()[0]
}

func densityProof(c *checker.Checker, decl *ast.Node) []int {
	if decl == nil {
		return nil
	}
	if ast.IsParameterDeclaration(decl) && checker.SoundRequirement(decl) == "dense" {
		return []int{decl.Pos()}
	}
	if ast.IsBindingElement(decl) && ast.IsArrayBindingPattern(decl.Parent) && decl.Initializer() == nil &&
		ast.IsVariableDeclaration(decl.Parent.Parent) && decl.AsBindingElement().DotDotDotToken == nil {
		call := decl.Parent.Parent.Initializer()
		i := slices.Index(decl.Parent.Elements(), decl)
		if call == nil || !ast.IsCallExpression(call) || i < 0 || i > 1 {
			return nil
		}
		_, _, split := pairProducer(c, call, "split", "parts")
		_, _, packet := pairProducer(c, call, "length", "packet")
		if (split || packet && i == 1) && checker.SoundRequirement(c.GetResolvedSignature(call).Declaration().Parameters()[0]) == "dense" {
			return []int{call.Pos(), decl.Pos()}
		}
	}
	if !ast.IsVariableDeclaration(decl) || decl.Initializer() == nil || !ast.IsCallExpression(decl.Initializer()) {
		return nil
	}
	call := decl.Initializer()
	if _, _, ok := pairProducer(c, call, "append", "concat"); ok &&
		checker.SoundRequirement(c.GetResolvedSignature(call).Declaration().Parameters()[0]) == "dense" {
		return []int{call.Pos(), decl.Pos()}
	}
	body := frozenPayload(c, call)
	if body == nil {
		return nil
	}
	if ast.IsArrayLiteralExpression(body) && !slices.ContainsFunc(body.Elements(), func(n *ast.Node) bool {
		return ast.IsOmittedExpression(n) || ast.IsSpreadElement(n)
	}) || ast.IsCallExpression(body) && ast.IsPropertyAccessExpression(body.Expression()) &&
		body.Expression().Name().Text() == "split" && c.GetTypeAtLocation(body.Expression().Expression()).IsStringLike() &&
		len(body.Arguments()) == 1 && ast.IsStringLiteral(body.Arguments()[0]) && body.Arguments()[0].Text() == "" {
		return []int{call.Pos(), body.Pos()}
	}
	return nil
}

func pairProducer(c *checker.Checker, call *ast.Node, op, post string) (*ast.Node, *ast.Node, bool) {
	sig := c.GetResolvedSignature(call)
	if sig == nil || sig.Declaration() == nil || !ast.IsFunctionDeclaration(sig.Declaration()) ||
		sig.Declaration().Body() == nil || len(call.Arguments()) != 2 || len(sig.Declaration().Parameters()) != 2 {
		return nil, nil, false
	}
	params := sig.Declaration().Parameters()
	if !ast.IsIdentifier(params[0].Name()) || checker.SoundRequirement(params[1]) != op+" "+params[0].Name().Text()+"; returns "+post {
		return nil, nil, false
	}
	return proofBinding(c, call.Arguments()[0]), proofBinding(c, call.Arguments()[1]), true
}

func reassemblyProof(c *checker.Checker, expr, xs, param *ast.Node, post string) []int {
	proof := []int{param.Pos()}
	if post == xs.Name().Text() && proofBinding(c, expr) == xs {
		return proof
	}
	if expr == nil {
		return nil
	}
	vector := checker.SoundRequirement(xs) == "dense"
	if vector && post == "concat" {
		array := frozenPayload(c, expr)
		if array == nil || !ast.IsArrayLiteralExpression(array) || len(array.Elements()) != 2 {
			return nil
		}
		a, b := array.Elements()[0], array.Elements()[1]
		if !ast.IsSpreadElement(a) || !ast.IsSpreadElement(b) || proofBinding(c, a.Expression()) != xs || proofBinding(c, b.Expression()) != param {
			return nil
		}
		return append(proof, array.Pos(), a.Pos(), b.Pos())
	}
	var parts []*ast.Node
	if post == "packet" || post == "parts" {
		if !ast.IsConstAssertion(expr) || !ast.IsArrayLiteralExpression(expr.Expression()) || len(expr.Expression().Elements()) != 2 {
			return nil
		}
		parts = expr.Expression().Elements()
		if post == "packet" {
			if proofBinding(c, parts[0]) != param || proofBinding(c, parts[1]) != xs {
				return nil
			}
			return append(proof, parts[0].Pos(), parts[1].Pos())
		}
	} else if vector {
		if !ast.IsCallExpression(expr) {
			return nil
		}
		if _, _, ok := pairProducer(c, expr, "append", "concat"); !ok {
			return nil
		}
		parts = expr.Arguments()
		proof = append(proof, expr.Pos())
	} else {
		if !ast.IsBinaryExpression(expr) || expr.AsBinaryExpression().OperatorToken.Kind != ast.KindPlusToken {
			return nil
		}
		parts = []*ast.Node{expr.AsBinaryExpression().Left, expr.AsBinaryExpression().Right}
		if post == "concat" {
			if proofBinding(c, parts[0]) != xs || proofBinding(c, parts[1]) != param {
				return nil
			}
			return append(proof, parts[0].Pos(), parts[1].Pos())
		}
	}
	for i, part := range parts {
		if decl := proofBinding(c, part); decl != nil && ast.IsVariableDeclaration(decl) {
			part = decl.Initializer()
		} else if decl != nil && ast.IsBindingElement(decl) && ast.IsArrayBindingPattern(decl.Parent) &&
			ast.IsVariableDeclaration(decl.Parent.Parent) && decl.Initializer() == nil && slices.Index(decl.Parent.Elements(), decl) == i {
			call := decl.Parent.Parent.Initializer()
			if call != nil && ast.IsCallExpression(call) {
				if data, k, ok := pairProducer(c, call, "split", "parts"); ok && data == xs && k == param {
					proof = append(proof, call.Pos(), decl.Pos())
					continue
				}
			}
		}
		if vector {
			part = frozenPayload(c, part)
		}
		if part == nil || !ast.IsCallExpression(part) || !ast.IsPropertyAccessExpression(part.Expression()) ||
			proofBinding(c, part.Expression().Expression()) != xs || part.Expression().Name().Text() != "slice" {
			return nil
		}
		args := part.Arguments()
		if len(args) != 2-i || proofBinding(c, args[1-i]) != param ||
			i == 0 && (!ast.IsNumericLiteral(args[0]) || args[0].Text() != "0") {
			return nil
		}
		proof = append(proof, part.Pos())
	}
	return proof
}

func checkRefinements(c *checker.Checker, file *ast.SourceFile) ([]SoundProof, error) {
	var proofs []SoundProof
	var failed *ast.Node
	var walk func(*ast.Node) bool
	walk = func(n *ast.Node) bool {
		failed = n
		record := func(goal string, premises []int) bool {
			if len(premises) == 0 {
				return false
			}
			proofs = append(proofs, SoundProof{File: file.FileName(), Site: n.Pos(), Goal: goal, Premises: premises})
			return true
		}
		switch n.Kind {
		case ast.KindElementAccessExpression:
			if !record("index", guardProof(c, n, n.AsElementAccessExpression().ArgumentExpression, n.Expression(), "index")) {
				return true
			}
		case ast.KindCallExpression, ast.KindReturnStatement:
			var fn *ast.Node
			if ast.IsCallExpression(n) {
				sig := c.GetResolvedSignature(n)
				if sig == nil || sig.Declaration() == nil {
					return true
				}
				fn = sig.Declaration()
			} else {
				fn = ast.GetContainingFunction(n)
			}
			if fn == nil {
				return true
			}
			if !ast.IsFunctionDeclaration(fn) {
				break
			}
			for i, param := range fn.Parameters() {
				req, post, _ := strings.Cut(checker.SoundRequirement(param), "; returns ")
				if req == "" || ast.IsReturnStatement(n) && post == "" {
					continue
				}
				var seq *ast.Node
				goal := req
				if op, name, ok := strings.Cut(req, " "); ok && (op == "index" || op == "split" || op == "length" || op == "append") {
					j := slices.IndexFunc(fn.Parameters()[:i], func(p *ast.Node) bool { return ast.IsIdentifier(p.Name()) && p.Name().Text() == name })
					if j < 0 {
						return true
					}
					if ast.IsReturnStatement(n) {
						if !record("returns "+post, reassemblyProof(c, n.Expression(), fn.Parameters()[j], param, post)) {
							return true
						}
						continue
					}
					if j >= len(n.Arguments()) {
						return true
					}
					seq, goal = n.Arguments()[j], op
					if op == "append" && checker.SoundRequirement(fn.Parameters()[j]) == "dense" &&
						(i >= len(n.Arguments()) || !record("dense", densityProof(c, proofBinding(c, n.Arguments()[i])))) {
						return true
					}
				}
				if !ast.IsCallExpression(n) || i >= len(n.Arguments()) || !record(goal, guardProof(c, n, n.Arguments()[i], seq, goal)) {
					return true
				}
			}
		}
		return n.ForEachChild(walk)
	}
	if file.ForEachChild(walk) {
		return nil, fmt.Errorf("%s:%d: no independent refinement derivation", file.FileName(), failed.Pos())
	}
	return proofs, nil
}

type runtimeNode struct {
	kind ast.Kind
	text string
}

func runtimeTree(file *ast.SourceFile, erase bool) ([]runtimeNode, error) {
	var tree []runtimeNode
	var unsupported *ast.Node
	var visit func(*ast.Node) bool
	visit = func(n *ast.Node) bool {
		if erase && ast.IsTypeParameterDeclaration(n) && ast.IsFunctionDeclaration(n.Parent) {
			return false
		}
		if erase && ast.IsConstAssertion(n) && ast.IsArrayLiteralExpression(n.Expression()) {
			return visit(n.Expression())
		}
		if erase && (ast.IsParameterDeclaration(n.Parent) || ast.IsVariableDeclaration(n.Parent) || ast.IsFunctionDeclaration(n.Parent)) && n.Parent.Type() == n {
			return false
		}
		item := runtimeNode{}
		switch n.Kind {
		case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNumericLiteral:
			item.kind = n.Kind
			item.text = n.Text()
			if n.Kind == ast.KindIdentifier && (item.text == "eval" || item.text == "Function") {
				unsupported = n
				return true
			}
		case ast.KindVariableDeclarationList:
			item.kind = n.Kind
			if !ast.IsVarConst(n) {
				unsupported = n
				return true
			}
		case ast.KindImportDeclaration, ast.KindImportClause, ast.KindNamedImports, ast.KindImportSpecifier:
			item.kind = n.Kind
			if ast.IsTypeOnlyImportOrExportDeclaration(n) {
				unsupported = n
				return true
			}
		case ast.KindExportKeyword, ast.KindFunctionDeclaration, ast.KindParameter, ast.KindBlock,
			ast.KindVariableStatement, ast.KindVariableDeclaration, ast.KindExpressionStatement, ast.KindArrayBindingPattern, ast.KindBindingElement,
			ast.KindIfStatement, ast.KindReturnStatement, ast.KindThrowStatement, ast.KindTryStatement,
			ast.KindCallExpression, ast.KindPropertyAccessExpression, ast.KindElementAccessExpression,
			ast.KindBinaryExpression, ast.KindParenthesizedExpression, ast.KindArrayLiteralExpression, ast.KindSpreadElement,
			ast.KindPlusToken, ast.KindMinusToken, ast.KindSlashToken, ast.KindGreaterThanToken, ast.KindGreaterThanEqualsToken,
			ast.KindLessThanToken, ast.KindLessThanEqualsToken, ast.KindAmpersandAmpersandToken,
			ast.KindBarBarToken, ast.KindEqualsEqualsEqualsToken, ast.KindExclamationEqualsEqualsToken,
			ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindTypeOfExpression, ast.KindEndOfFile:
			item.kind = n.Kind
		default:
			unsupported = n
			return true
		}
		tree = append(tree, item)
		if n.ForEachChild(visit) {
			return true
		}
		tree = append(tree, runtimeNode{})
		return false
	}
	if file.ForEachChild(visit) {
		return nil, fmt.Errorf("%s:%d: unsupported %s", file.FileName(), unsupported.Pos(), unsupported.Kind)
	}
	return tree, nil
}
