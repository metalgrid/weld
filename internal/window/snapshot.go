package window

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/metalgrid/weld/internal/semantics"
	"github.com/metalgrid/weld/internal/tablesem"
	"github.com/metalgrid/weld/ui"
)

const accessibilityWindowID ui.ID = "__weld_window__"

// accessibilityFrame owns only the geometry from one presented frame. Its zero
// value means no frame is available. It does not retain the paint context or
// commands, which may contain editor contents.
type accessibilityFrame struct {
	viewport ui.Rect
	bounds   map[ui.ID]ui.Rect
}

// captureAccessibilityFrame copies geometry on the window thread. Enable bounds
// collection and set the viewport clip on the paint context before painting.
// Capture only a presented frame, and drop the capture when its geometry is no
// longer current. A nil context returns the zero frame.
func (t *inputTree) captureAccessibilityFrame(ctx *ui.PaintContext, size ui.Size) accessibilityFrame {
	if ctx == nil {
		return accessibilityFrame{}
	}
	frame := accessibilityFrame{viewport: ui.Rect{Width: size.Width, Height: size.Height}}
	for _, node := range t.nodes {
		if node.accessibility == nil && node.tableAccess == nil {
			continue
		}
		if bounds, ok := ctx.AccessibilityBounds(node.id); ok {
			if frame.bounds == nil {
				frame.bounds = make(map[ui.ID]ui.Rect)
			}
			frame.bounds[node.id] = bounds
		}
	}
	return frame
}

// accessibilitySnapshot joins a capture from this tree to live state on the
// window thread without changing input eligibility, dispatching, or painting.
// Pass a zero frame before first presentation or after losing the frame. The
// returned immutable snapshot can be published to concurrent readers. An error
// returns no tree; callers must not reuse an older publication as a fallback.
func (t *inputTree) accessibilitySnapshot(router *ui.Router, title string, frame accessibilityFrame) (semantics.Snapshot, error) {
	root := t.accessibilityRootID()
	nodes := []semantics.Node{{ID: root, Role: semantics.RoleGroup, Label: title, Bounds: frame.viewport}}
	if len(frame.bounds) != 0 {
		t.refreshNodes(router, true)
		focused := router.Focused()
		for _, input := range t.nodes {
			if !input.visible || (input.accessibility == nil && input.tableAccess == nil) {
				continue
			}
			bounds, ok := frame.bounds[input.id]
			if !ok {
				continue
			}
			node, err := input.accessibilityLeaf(root, focused, bounds)
			if err != nil {
				// Provider data can contain private text. Do not include it in errors.
				return semantics.Snapshot{}, fmt.Errorf("window: accessibility leaf %d: %w", len(nodes), err)
			}
			if node.Role == 0 {
				continue
			}
			if len(nodes) == semantics.MaxNodes {
				return semantics.Snapshot{}, fmt.Errorf("window: accessibility snapshot exceeds %d nodes", semantics.MaxNodes)
			}
			nodes = append(nodes, node)
		}
	}
	return semantics.NewSnapshot(nodes)
}

// Use all discovered IDs, even those that cannot produce leaves, so visibility
// or paint changes can never change the synthetic ID for this fixed tree.
func (t *inputTree) accessibilityRootID() ui.ID {
	id := accessibilityWindowID
	for suffix := 1; ; suffix++ {
		if _, ok := t.ids[id]; !ok {
			return id
		}
		id = accessibilityWindowID + ":" + ui.ID(strconv.Itoa(suffix))
	}
}

func (n inputNode) accessibilityLeaf(parent, focused ui.ID, bounds ui.Rect) (semantics.Node, error) {
	if n.tableAccess != nil {
		name, row, column := tablesem.Selection(n.tableAccess)
		if name == "" {
			return semantics.Node{}, nil
		}
		node := semantics.Node{
			ID: n.id, Parent: parent, Role: semantics.RoleTable, Label: name, Bounds: bounds,
			Disabled: n.disabled, SelectedRow: row, SelectedColumn: column,
		}
		if !n.disabled {
			node.Actions = semantics.ActionFocus
			node.Focused = n.id == focused
		}
		return node, nil
	}
	metadata := n.accessibility.Accessibility()
	// Use only the provider's name, including for unnamed editors. Never
	// derive a label from the ID, widget contents, or paint commands.
	node := semantics.Node{ID: n.id, Parent: parent, Label: metadata.Name, Bounds: bounds, Disabled: n.disabled}
	switch metadata.Role {
	case 0:
		return semantics.Node{}, nil
	case ui.RoleButton:
		node.Role = semantics.RoleButton
	case ui.RoleCheckbox:
		node.Role = semantics.RoleCheckbox
	case ui.RoleSwitch:
		node.Role = semantics.RoleSwitch
	case ui.RoleTextField:
		node.Role = semantics.RoleTextField
	case ui.RolePasswordField:
		node.Role = semantics.RolePasswordField
	case ui.RoleLabel:
		if metadata.Focusable || metadata.Activatable {
			return semantics.Node{}, errors.New("label cannot advertise focus or activation")
		}
		node.Role = semantics.RoleLabel
	default:
		return semantics.Node{}, fmt.Errorf("unknown accessibility role %d", metadata.Role)
	}
	if metadata.Checked && node.Role != semantics.RoleCheckbox && node.Role != semantics.RoleSwitch {
		return semantics.Node{}, errors.New("checked state requires a checkbox or switch")
	}
	if metadata.Activatable && (node.Role == semantics.RoleTextField || node.Role == semantics.RolePasswordField) {
		return semantics.Node{}, errors.New("editor cannot advertise activation")
	}
	node.Checked = metadata.Checked
	if !n.disabled {
		if metadata.Focusable {
			node.Actions |= semantics.ActionFocus
			node.Focused = n.id == focused
		}
		if metadata.Activatable {
			node.Actions |= semantics.ActionActivate
		}
	}
	return node, nil
}
