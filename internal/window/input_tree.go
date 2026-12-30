package window

import (
	"errors"
	"fmt"

	"github.com/metalgrid/weld/internal/editor"
	"github.com/metalgrid/weld/internal/overlay"
	"github.com/metalgrid/weld/internal/tablesem"
	"github.com/metalgrid/weld/ui"
)

// Leave room for normal nesting while bounding recursive discovery and layout.
const maxInputDepth = 256

type inputTree struct {
	nodes []inputNode // Preorder, with each subtree occupying a contiguous span.
	ids   map[ui.ID]int

	yield func(ui.Element, bool) bool // Cached to avoid allocating at each provider call.
	next  int
	end   int
}

type inputNode struct {
	id                ui.ID
	children          ui.InputChildrenProvider
	tabStop           ui.TabStop
	accessibility     ui.AccessibilityProvider
	tableAccess       *tablesem.Slot
	multiline         *editor.Multiline
	end               int // One past the subtree, or zero while discovering it.
	root              bool
	visibleFromParent bool // The parent's answer for this pass; consumed in preorder.
	eligible          bool
	visible           bool // Effective state from the last accessibility pass.
	disabled          bool
}

func (t *inputTree) add(router *ui.Router, element ui.Element, root bool) error {
	if isNil(element) {
		return errors.New("nil element")
	}
	if !root && overlay.Of(element) != nil {
		return errors.New("window: overlay host must be the window root")
	}
	if err := router.Register(element); err != nil {
		return err
	}
	id := element.ID()
	stop, _ := element.(ui.TabStop)
	accessibility, _ := element.(ui.AccessibilityProvider)
	t.ids[id] = len(t.nodes)
	t.nodes = append(t.nodes, inputNode{
		id: id, tabStop: stop, accessibility: accessibility, tableAccess: tablesem.Of(element), multiline: editor.Lines(element),
		root: root, end: len(t.nodes) + 1,
	})
	return nil
}

func (t *inputTree) discover(router *ui.Router, element ui.Element, depth int) error {
	if depth >= maxInputDepth {
		return fmt.Errorf("input tree exceeds maximum depth %d", maxInputDepth)
	}
	if isNil(element) {
		return errors.New("nil element")
	}
	id := element.ID()
	if index, exists := t.ids[id]; exists && t.nodes[index].end == 0 {
		return fmt.Errorf("duplicate element ID %q on ancestor path (cycle or reused ID)", id)
	}
	index := len(t.nodes)
	if err := t.add(router, element, depth == 0); err != nil {
		return err
	}
	if provider, ok := element.(ui.InputChildrenProvider); ok {
		t.nodes[index].end = 0
		t.nodes[index].children = provider
		var err error
		provider.InputChildren(func(child ui.Element, _ bool) bool {
			if err == nil {
				err = t.discover(router, child, depth+1)
			}
			return err == nil
		})
		if err != nil {
			return fmt.Errorf("children of %q: %w", id, err)
		}
	}
	t.nodes[index].end = len(t.nodes)
	return nil
}

func (t *inputTree) refresh(router *ui.Router) {
	t.refreshNodes(router, false)
}

// The accessibility pass follows visible disabled branches without changing
// the eligibility cached for input dispatch. Neither pass follows hidden branches.
func (t *inputTree) refreshNodes(router *ui.Router, accessibility bool) {
	disabledEnd := 0
	for i := range t.nodes {
		node := &t.nodes[i]
		visible := node.root || node.visibleFromParent
		node.visibleFromParent = false
		disabled := i < disabledEnd || (visible && router.Disabled(node.id))
		if accessibility {
			node.visible, node.disabled = visible, disabled
			if disabled {
				disabledEnd = max(disabledEnd, node.end)
			}
		} else {
			node.eligible = visible && !disabled
		}
		if visible && (!disabled || accessibility) && node.children != nil && i+1 < node.end {
			t.next, t.end = i+1, node.end
			node.children.InputChildren(t.yield)
		}
	}
}

func (t *inputTree) visit(child ui.Element, visible bool) bool {
	if t.next >= t.end {
		return false
	}
	node := &t.nodes[t.next]
	if isNil(child) || child.ID() != node.id {
		// The provider broke its fixed-tree contract. Leave the remaining
		// children hidden rather than assigning visibility to the wrong ID.
		t.next = t.end
		return false
	}
	node.visibleFromParent = visible
	t.next = node.end
	return true
}
