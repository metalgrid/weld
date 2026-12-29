// Package semantics describes accessibility trees without depending on widgets,
// platform services, or action dispatch.
package semantics

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/ui"
)

const (
	// MaxNodes bounds the number of nodes in one snapshot.
	MaxNodes = 4096
	// MaxIDBytes bounds the length of one node ID in bytes.
	MaxIDBytes = 256
	// MaxLabelBytes bounds the length of one accessible label in bytes.
	MaxLabelBytes = 4096
)

// Role identifies the kind of object represented by a node.
type Role uint8

const (
	RoleGroup Role = iota + 1
	RoleButton
	RoleCheckbox
	RoleSwitch
	RoleTextField
	RolePasswordField
	RoleLabel
	// RoleWindow identifies a local root in an application snapshot.
	RoleWindow
	// RoleTable identifies an explicitly named table with no accessible children.
	RoleTable
)

// Action is a bit set of operations the producer permits on a node. It does
// not carry handlers or dispatch actions.
type Action uint8

const (
	ActionFocus Action = 1 << iota
	ActionActivate
)

// Node is an accessibility description made entirely of values. An editor's
// Label must be its explicit accessible name, never its value, preedit,
// placeholder, or masked display text. There is no field for editor contents.
type Node struct {
	ID       ui.ID // The producer keeps this ID stable across snapshots.
	Parent   ui.ID // Empty only for the root.
	Role     Role
	Label    string
	Bounds   ui.Rect // Window-relative logical coordinates.
	Focused  bool
	Disabled bool // Effective state, including any inherited disablement.
	Checked  bool // Only meaningful for checkboxes and switches.
	Actions  Action

	// Only meaningful for tables. Positions are one-based; zero means absent.
	SelectedRow    int
	SelectedColumn int
}

// Allows reports whether the producer permits the given single action.
func (n Node) Allows(action Action) bool {
	return (action == ActionFocus || action == ActionActivate) && n.Actions&action != 0
}

func (n Node) validate() error {
	if len(n.ID) == 0 || len(n.ID) > MaxIDBytes || !utf8.ValidString(string(n.ID)) || strings.ContainsRune(string(n.ID), 0) {
		return fmt.Errorf("invalid ID (must be nonempty UTF-8 without NUL and at most %d bytes)", MaxIDBytes)
	}
	if len(n.Label) > MaxLabelBytes || !utf8.ValidString(n.Label) || strings.ContainsRune(n.Label, 0) {
		return fmt.Errorf("invalid label (must be UTF-8 without NUL and at most %d bytes)", MaxLabelBytes)
	}
	bounds := n.Bounds
	if bounds.Width < 0 || bounds.Height < 0 {
		return errors.New("negative bounds size")
	}
	for _, v := range [...]float32{bounds.X, bounds.Y, bounds.Width, bounds.Height, bounds.X + bounds.Width, bounds.Y + bounds.Height} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return errors.New("non-finite bounds")
		}
	}
	var permitted Action
	switch n.Role {
	case RoleGroup:
	case RoleLabel:
		if n.Label == "" {
			return errors.New("label requires a name")
		}
	case RoleButton, RoleCheckbox, RoleSwitch:
		permitted = ActionFocus | ActionActivate
	case RoleTextField, RolePasswordField:
		permitted = ActionFocus
	case RoleTable:
		if n.Label == "" {
			return errors.New("table requires a name")
		}
		permitted = ActionFocus
	default:
		return fmt.Errorf("unknown role %d", n.Role)
	}
	if n.Role != RoleTable && (n.SelectedRow != 0 || n.SelectedColumn != 0) {
		return errors.New("selection requires a table")
	}
	if n.SelectedRow < 0 || n.SelectedColumn < 0 || (n.SelectedRow == 0 && n.SelectedColumn != 0) {
		return errors.New("invalid table selection")
	}
	if n.Checked && n.Role != RoleCheckbox && n.Role != RoleSwitch {
		return errors.New("checked state requires a checkbox or switch")
	}
	if n.Disabled && n.Actions != 0 {
		return errors.New("disabled node has actions")
	}
	if n.Actions&^permitted != 0 {
		return errors.New("actions not permitted for this role")
	}
	if n.Focused && !n.Allows(ActionFocus) {
		return errors.New("focused node must permit focus")
	}
	return nil
}

// Snapshot is an immutable tree safe for concurrent readers. Its zero value
// has no nodes. Copies share only read-only storage. An application snapshot
// contains multiple independent trees, addressed by scoped IDs.
type Snapshot struct {
	nodes    []Node
	byID     map[ui.ID]int
	children map[ui.ID][]ui.ID
	focused  ui.ID
	app      *applicationTrees
	prefix   ui.ID // Set only on a published view of a local tree.
}

// NewSnapshot accepts a single nonempty tree in parent-before-child order.
// Each parent must be an earlier group, so cycles and disconnected nodes are
// rejected without recursion. A disabled group must have only disabled children.
// Input order determines sibling order. The caller may reuse the input slice
// after this returns.
func NewSnapshot(nodes []Node) (Snapshot, error) {
	if len(nodes) == 0 || len(nodes) > MaxNodes {
		return Snapshot{}, fmt.Errorf("semantics: expected 1 to %d nodes, got %d", MaxNodes, len(nodes))
	}
	snapshot := Snapshot{
		nodes:    make([]Node, 0, len(nodes)),
		byID:     make(map[ui.ID]int, len(nodes)),
		children: make(map[ui.ID][]ui.ID),
	}
	for i, node := range nodes {
		if err := node.validate(); err != nil {
			return Snapshot{}, fmt.Errorf("semantics: node %d: %w", i, err)
		}
		if _, ok := snapshot.byID[node.ID]; ok {
			return Snapshot{}, fmt.Errorf("semantics: node %d: duplicate ID", i)
		}
		if i == 0 {
			if node.Parent != "" {
				return Snapshot{}, errors.New("semantics: root has a parent")
			}
			// An empty substring can still retain the producer's backing storage.
			node.Parent = ""
		} else {
			if node.Parent == "" {
				return Snapshot{}, fmt.Errorf("semantics: node %d: more than one root", i)
			}
			// Check length before hashing a caller-supplied parent ID.
			if len(node.Parent) > MaxIDBytes {
				return Snapshot{}, fmt.Errorf("semantics: node %d: parent ID exceeds %d bytes", i, MaxIDBytes)
			}
			parentIndex, ok := snapshot.byID[node.Parent]
			if !ok || snapshot.nodes[parentIndex].Role != RoleGroup {
				return Snapshot{}, fmt.Errorf("semantics: node %d: parent must be an earlier group", i)
			}
			parent := snapshot.nodes[parentIndex]
			if parent.Disabled && !node.Disabled {
				return Snapshot{}, fmt.Errorf("semantics: node %d: enabled child of a disabled group", i)
			}
			node.Parent = parent.ID
		}
		// Do not retain potentially much larger backing strings from the producer.
		node.ID = ui.ID(strings.Clone(string(node.ID)))
		node.Label = strings.Clone(node.Label)
		if node.Focused {
			if snapshot.focused != "" {
				return Snapshot{}, fmt.Errorf("semantics: node %d: more than one focused node", i)
			}
			snapshot.focused = node.ID
		}
		snapshot.byID[node.ID] = i
		snapshot.nodes = append(snapshot.nodes, node)
		if node.Parent != "" {
			snapshot.children[node.Parent] = append(snapshot.children[node.Parent], node.ID)
		}
	}
	return snapshot, nil
}

const treeGenerationBytes = 1 + 16

// WithTreeGeneration scopes a local snapshot's published IDs without copying
// its immutable storage. Generation zero preserves the original local IDs.
func (s Snapshot) WithTreeGeneration(generation uint64) Snapshot {
	if len(s.nodes) != 0 {
		s.prefix = ""
		if generation != 0 {
			// Valid local IDs cannot contain NUL, so no generated ID can
			// alias an arbitrary ID published by the original tree.
			s.prefix = ui.ID(fmt.Sprintf("\x00%016x", generation))
		}
	}
	return s
}

func splitTreeID(id ui.ID) (generation uint64, local ui.ID, ok bool) {
	if len(id) == 0 || len(id) > MaxIDBytes+treeGenerationBytes {
		return 0, "", false
	}
	if id[0] == 0 {
		if len(id) <= treeGenerationBytes {
			return 0, "", false
		}
		prefix := string(id[1:treeGenerationBytes])
		var err error
		generation, err = strconv.ParseUint(prefix, 16, 64)
		if err != nil || generation == 0 || strings.ContainsAny(prefix, "ABCDEF") {
			return 0, "", false
		}
		id = id[treeGenerationBytes:]
	}
	return generation, id, len(id) <= MaxIDBytes && !strings.ContainsRune(string(id), 0)
}

func (s Snapshot) publishedID(id ui.ID) ui.ID {
	if id == "" {
		return ""
	}
	return s.prefix + id
}

func (s Snapshot) publishedNode(node Node) Node {
	node.ID = s.publishedID(node.ID)
	node.Parent = s.publishedID(node.Parent)
	return node
}

// Root returns the root of a local tree, or an empty ID for a zero or
// application snapshot. Use Roots for an application snapshot.
func (s Snapshot) Root() ui.ID {
	if len(s.nodes) == 0 {
		return ""
	}
	return s.publishedID(s.nodes[0].ID)
}

// Focused returns the focused node ID of a local tree, or an empty ID when
// no node has focus or the snapshot describes multiple independent trees.
func (s Snapshot) Focused() ui.ID {
	return s.publishedID(s.focused)
}

// Node looks up the description of a node by ID.
func (s Snapshot) Node(id ui.ID) (Node, bool) {
	if s.app != nil {
		t, local := s.app.lookup(id)
		if node, ok := t.tree.Node(local); ok {
			return t.scopeNode(node), true
		}
		return Node{}, false
	}
	if local, ok := strings.CutPrefix(string(id), string(s.prefix)); ok {
		if i, ok := s.byID[ui.ID(local)]; ok {
			return s.publishedNode(s.nodes[i]), true
		}
	}
	return Node{}, false
}

// Nodes returns a caller-owned copy of the nodes in input order.
func (s Snapshot) Nodes() []Node {
	if s.app != nil {
		return s.app.nodes()
	}
	nodes := slices.Clone(s.nodes)
	if s.prefix != "" {
		for i, n := range nodes {
			nodes[i] = s.publishedNode(n)
		}
	}
	return nodes
}

// Children returns the immediate child IDs in sibling order. The caller owns
// the returned slice. A missing node or a leaf returns nil.
func (s Snapshot) Children(parent ui.ID) []ui.ID {
	if s.app != nil {
		t, local := s.app.lookup(parent)
		children := t.tree.Children(local)
		for i, child := range children {
			children[i] = t.prefix + child
		}
		return children
	}
	local, ok := strings.CutPrefix(string(parent), string(s.prefix))
	if !ok {
		return nil
	}
	children := slices.Clone(s.children[ui.ID(local)])
	if s.prefix != "" {
		for i, id := range children {
			children[i] = s.publishedID(id)
		}
	}
	return children
}
