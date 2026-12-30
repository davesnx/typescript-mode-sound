package s20

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/core"
	"github.com/microsoft/TypeScript/tsc/internal/json"
	lab "github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"
)

func Analyze(c *lab.Context) {
	if c.Program.Options().GetModuleResolutionKind() != core.ModuleResolutionKindNodeNext &&
		c.Program.Options().GetModuleResolutionKind() != core.ModuleResolutionKindNode16 {
		return
	}
	lab.Walk(c.File.AsNode(), func(n *ast.Node) {
		if n.Kind != ast.KindStringLiteral || n.Parent == nil {
			return
		}
		if !ast.IsImportDeclaration(n.Parent) && !ast.IsExportDeclaration(n.Parent) &&
			!ast.IsExternalModuleReference(n.Parent) && !ast.IsRequireCall(n.Parent, false) {
			return
		}
		spec := n
		name := spec.Text()
		if name == "" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "#") {
			return
		}
		parts := strings.Split(name, "/")
		if strings.HasPrefix(name, "@") {
			if len(parts) != 2 {
				return
			}
		} else if len(parts) != 1 {
			return
		}
		mode := c.Program.GetEmitSyntaxForUsageLocation(c.File, spec)
		branch := ""
		switch mode {
		case core.ResolutionModeESM:
			branch = "import"
		case core.ResolutionModeCommonJS:
			branch = "require"
		default:
			return
		}
		fs := c.Program.FS()
		var packageDir string
		for dir := tspath.GetDirectoryPath(c.File.FileName()); ; {
			candidate := tspath.CombinePaths(dir, "node_modules", name)
			if fs.FileExists(tspath.CombinePaths(candidate, "package.json")) {
				packageDir = candidate
				break
			}
			parent := tspath.GetDirectoryPath(dir)
			if parent == dir {
				return
			}
			dir = parent
		}
		content, ok := fs.ReadFile(tspath.CombinePaths(packageDir, "package.json"))
		if !ok {
			return
		}
		var pkg struct {
			Exports map[string]json.Value `json:"exports"`
		}
		if json.Unmarshal([]byte(content), &pkg) != nil {
			c.Review(n, "package exports cannot be inspected")
			return
		}
		exports := pkg.Exports
		if root, ok := exports["."]; ok {
			var rootExports map[string]json.Value
			if json.Unmarshal(root, &rootExports) != nil {
				c.Review(n, "package root exports cannot be inspected")
				return
			}
			exports = rootExports
		}
		if exports == nil {
			return
		}
		for condition := range exports {
			if condition != "types" && condition != "import" && condition != "require" && condition != "default" {
				c.Review(n, "package export conditions exceed the supported Node host subset")
				return
			}
		}
		target := stringValue(exports[branch])
		if target == "" {
			return
		}
		var selected map[string]json.Value
		if json.Unmarshal(exports[branch], &selected) == nil && selected != nil {
			for condition := range selected {
				if condition != "types" && condition != "default" {
					c.Review(n, "branch conditions exceed the supported Node host subset")
					return
				}
			}
		}
		if !fs.FileExists(tspath.NormalizePath(tspath.CombinePaths(packageDir, target))) {
			c.Review(n, "selected runtime target is absent from the package")
			return
		}
		other := "require"
		if branch == other {
			other = "import"
		}
		otherTarget := stringValue(exports[other])
		resolved := c.Program.GetResolvedModuleFromModuleSpecifier(c.File, spec)
		if resolved == nil || !resolved.IsResolved() {
			c.Review(n, "selected runtime branch has no resolved declaration")
			return
		}
		if selected != nil {
			expected := stringValue(selected["types"])
			if expected == "" {
				c.Review(n, "branch declaration is not an explicit path")
				return
			}
			expectedPath := tspath.NormalizePath(tspath.CombinePaths(packageDir, expected))
			resolvedPath := tspath.NormalizePath(resolved.ResolvedFileName)
			if expectedPath != resolvedPath {
				expectedReal := fs.Realpath(expectedPath)
				resolvedReal := fs.Realpath(resolvedPath)
				if expectedReal == "" || resolvedReal == "" {
					c.Review(n, "cannot verify declaration paths through the package filesystem")
				} else if tspath.NormalizePath(expectedReal) != tspath.NormalizePath(resolvedReal) {
					c.Bug(n, "resolved declaration does not match the selected runtime branch")
				}
			}
			return
		}
		if otherTarget != "" && target != otherTarget && stringValue(exports["types"]) != "" {
			c.Review(n, "shared declaration must describe both import and require runtimes")
			return
		}
		if otherTarget != "" && target != otherTarget {
			c.Review(n, "runtime branches lack paired declarations")
		}
	})
}

func stringValue(raw json.Value) string {
	var value string
	if json.Unmarshal(raw, &value) == nil && strings.HasPrefix(value, "./") {
		return value
	}
	var nested map[string]json.Value
	if json.Unmarshal(raw, &nested) == nil {
		return stringValue(nested["default"])
	}
	return ""
}
