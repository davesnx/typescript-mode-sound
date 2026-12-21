package soundlab_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab"
	"github.com/microsoft/TypeScript/tsc/internal/soundlab/labtest"
)

func TestSourceScope(t *testing.T) {
	t.Parallel()
	calls := 0
	labtest.Files(t, func(c *soundlab.Context) {
		calls++
		if c.File.FileName() != "/main.ts" {
			t.Fatalf("unexpected report site: %s", c.File.FileName())
		}
		soundlab.Walk(c.File.AsNode(), func(n *ast.Node) {
			if ast.IsCallExpression(n) {
				c.Review(n, "external call")
			}
		})
	}, map[string]string{
		"/main.ts":       "/* @sound assume ./dep */ import { read } from './dep';\nread();",
		"/dep.d.ts":      "export declare function read(): string;",
		"/other.js":      "read();",
		"/tsconfig.json": `{"compilerOptions":{"allowJs":true,"skipLibCheck":true},"files":["main.ts","other.js"]}`,
	}, "review:2")
	if calls != 1 {
		t.Fatalf("expected a single sound-on pass, got %d", calls)
	}
}
