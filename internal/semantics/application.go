package semantics

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/metalgrid/weld/ui"
)

const (
	// MaxWindows bounds the number of immediate children of an application.
	MaxWindows = MaxNodes
	// MaxScopedIDBytes allows a lifetime prefix without reducing MaxIDBytes.
	MaxScopedIDBytes = scopeBytes + 1 + MaxIDBytes
	// MaxPublishedIDBytes also allows a tree generation on a replaced root.
	MaxPublishedIDBytes = MaxScopedIDBytes + treeGenerationBytes
	scopeBytes          = 16
)

// WindowSnapshot describes one live window. Scope must be nonzero and must
// not be reused, even after the window disappears from the application.
type WindowSnapshot struct {
	Scope uint64
	Tree  Snapshot
}

type applicationTrees struct {
	byScope map[uint64]scopedTree
	roots   []ui.ID
}

type scopedTree struct {
	prefix ui.ID
	tree   Snapshot
}

// NewApplicationSnapshot composes validated local trees in window order. It
// shares their immutable storage, keeps focus and geometry local to each tree,
// and leaves the application root to the transport. A zero tree is omitted.
func NewApplicationSnapshot(windows []WindowSnapshot) (Snapshot, error) {
	if len(windows) > MaxWindows {
		return Snapshot{}, fmt.Errorf("semantics: application exceeds %d windows", MaxWindows)
	}
	app := &applicationTrees{byScope: make(map[uint64]scopedTree, len(windows))}
	for _, w := range windows {
		if _, duplicate := app.byScope[w.Scope]; w.Scope == 0 || duplicate || w.Tree.app != nil {
			return Snapshot{}, errors.New("semantics: invalid window scope or tree")
		}
		t := scopedTree{prefix: ui.ID(fmt.Sprintf("%016x/", w.Scope)), tree: w.Tree}
		app.byScope[w.Scope] = t
		if root := w.Tree.Root(); root != "" {
			app.roots = append(app.roots, t.prefix+root)
		}
	}
	return Snapshot{app: app}, nil
}

// SplitScopedID recovers a window lifetime and the ID as published by that
// window, including any tree generation. It bounds input before parsing.
func SplitScopedID(id ui.ID) (scope uint64, local ui.ID, ok bool) {
	if len(id) <= scopeBytes+1 || len(id) > MaxPublishedIDBytes || id[scopeBytes] != '/' {
		return 0, "", false
	}
	prefix := string(id[:scopeBytes])
	if strings.ContainsAny(prefix, "ABCDEF") {
		return 0, "", false
	}
	scope, err := strconv.ParseUint(prefix, 16, 64)
	if err != nil || scope == 0 {
		return 0, "", false
	}
	local = id[scopeBytes+1:]
	if _, _, ok := splitTreeID(local); !ok {
		return 0, "", false
	}
	return scope, local, true
}

// Roots returns the top-level nodes in window order. The caller owns the
// returned slice; an empty publication has no roots.
func (s Snapshot) Roots() []ui.ID {
	if s.app != nil {
		return slices.Clone(s.app.roots)
	}
	if root := s.Root(); root != "" {
		return []ui.ID{root}
	}
	return nil
}

func (t scopedTree) scopeNode(n Node) Node {
	n.ID = t.prefix + n.ID
	if n.Parent != "" {
		n.Parent = t.prefix + n.Parent
	} else if n.Role == RoleGroup {
		n.Role = RoleWindow
	}
	return n
}

func (a *applicationTrees) lookup(id ui.ID) (scopedTree, ui.ID) {
	scope, local, _ := SplitScopedID(id)
	return a.byScope[scope], local
}

func (a *applicationTrees) nodes() []Node {
	var nodes []Node
	for _, root := range a.roots {
		t, _ := a.lookup(root)
		for _, n := range t.tree.nodes {
			nodes = append(nodes, t.scopeNode(t.tree.publishedNode(n)))
		}
	}
	return nodes
}
