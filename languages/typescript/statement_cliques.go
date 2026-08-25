package typescript

import (
	"sort"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

// applyStatementCliques connects the declarations referenced by a module-level
// expression statement to each other.
//
// A declaration's own deps only cover the references inside its initialiser or
// body, so a bare statement such as `mirror = source`, `api.login(email,
// password)` or `console.log(a, b)` produces no edge at all even though it ties
// those declarations together. Every name the statement mentions is treated as
// connected to every other name it mentions.
//
// Only statements at module level need this. A statement inside a function body
// is already covered by the enclosing declaration's own dependency resolution.
func (ctx *moduleParseContext) applyStatementCliques(root *tree_sitter.Node) {
	if root == nil {
		return
	}

	nameToID := ctx.declarationNameIndex()
	extra := map[int]map[int]struct{}{}

	for i := uint(0); i < root.NamedChildCount(); i++ {
		child := root.NamedChild(i)
		if child == nil || child.Kind() != "expression_statement" {
			continue
		}
		addCliqueEdges(extra, ctx.statementDeclarationIDs(child, nameToID))
	}

	ctx.mergeExtraDeps(extra)
}

// statementDeclarationIDs reports the ids of the module-level declarations a
// statement references, skipping names bound inside the statement itself such as
// the parameters of a callback argument.
func (ctx *moduleParseContext) statementDeclarationIDs(statement *tree_sitter.Node, nameToID map[string]int) []int {
	localBindings := ctx.collectLocalBindings(statement)

	seen := map[int]struct{}{}
	ids := make([]int, 0, 4)
	for _, identifier := range ctx.collectIdentifierNames(statement) {
		if _, isLocal := localBindings[identifier]; isLocal {
			continue
		}
		id, ok := nameToID[identifier]
		if !ok {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func addCliqueEdges(dst map[int]map[int]struct{}, ids []int) {
	if len(ids) < 2 {
		return
	}

	for _, from := range ids {
		for _, to := range ids {
			if from == to {
				continue
			}
			if dst[from] == nil {
				dst[from] = map[int]struct{}{}
			}
			dst[from][to] = struct{}{}
		}
	}
}

func (ctx *moduleParseContext) mergeExtraDeps(extra map[int]map[int]struct{}) {
	if len(extra) == 0 {
		return
	}

	for i := range ctx.decls {
		added, ok := extra[ctx.decls[i].id]
		if !ok {
			continue
		}
		ctx.decls[i].deps = mergeDepIDs(ctx.decls[i].deps, added)
	}
}

func mergeDepIDs(existing []int, added map[int]struct{}) []int {
	merged := map[int]struct{}{}
	for _, dep := range existing {
		merged[dep] = struct{}{}
	}
	for dep := range added {
		merged[dep] = struct{}{}
	}

	out := make([]int, 0, len(merged))
	for dep := range merged {
		out = append(out, dep)
	}
	sort.Ints(out)
	return out
}
