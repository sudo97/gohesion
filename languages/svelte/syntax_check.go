package svelte

// HasSyntaxError reports whether the parser fails to recognise some part of a
// component, in its markup or in one of its scripts. Declarations and
// references in the unrecognised part can be missing from the graph that
// ParseEntries returns.
func HasSyntaxError(src string) (bool, error) {
	tree, code, err := parseSvelteTree(src)
	if err != nil {
		return false, err
	}
	defer tree.Close()

	root := tree.RootNode()
	if root.HasError() {
		return true, nil
	}

	blocks := extractScriptBlocks(root, code)
	moduleNames, err := moduleScriptNames(blocks)
	if err != nil {
		return false, err
	}
	for _, block := range blocks {
		hasError, err := scriptHasSyntaxError(block, moduleNames)
		if err != nil || hasError {
			return hasError, err
		}
	}
	return false, nil
}

func scriptHasSyntaxError(block scriptBlock, moduleNames map[string]struct{}) (bool, error) {
	source := block.source
	if !block.isModuleCtx {
		rewritten, err := rewriteReactiveStatements(source, moduleNames)
		if err != nil {
			return false, err
		}
		source = rewritten.source
	}

	tree, err := parseTypeScriptTree([]byte(source))
	if err != nil {
		return false, err
	}
	defer tree.Close()
	return tree.RootNode().HasError(), nil
}
