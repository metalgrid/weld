package css

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const sparseFuzzStateCount = 1 << 6

func FuzzSparseCascade(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0, 2, 63, 63, 63, 28, 30, 29, 6, 7, 1, 2, 3, 4, 5})
	f.Add([]byte{0, 0, 1, 1, 2, 4, 3, 5, 0, 0, 3, 2, 1, 4, 6, 0})
	for i := byte(1); i <= 6; i++ {
		f.Add([]byte{i, i % 3, 1, 3})
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		// Mutations choose from a bounded grammar rather than mostly producing
		// parse errors. At most three hosts have 64 states and four targets each
		// (769 subjects including root), with short names and a few small rules.
		var choices [16]byte
		copy(choices[:], data)
		fixture := sparseFuzzFixture(choices)
		fixture.compare(t)
	})
}

type sparseFuzzCase struct {
	hosts   []SparseHost
	sources [3][]Source // Base, light and dark.
	invalid bool
}

func sparseFuzzFixture(b [16]byte) sparseFuzzCase {
	var c sparseFuzzCase
	states := [...]string{":hover", ":focus", ":active", ":disabled", ":checked", ":selected", ":hover:checked", ":focus:active:selected"}
	for i := range 1 + int(b[2]%3) {
		kind := "button"
		if i != 0 && b[6+i]&1 != 0 {
			kind = "label"
		}
		identity := Subject{Type: kind, ID: fmt.Sprintf("h%d", i)}
		switch b[6+i] >> 1 & 3 {
		case 1:
			identity.Classes = []string{"tone"}
		case 2:
			identity.Classes = []string{"raised", "tone", "tone"}
		case 3:
			identity.Classes = []string{"tone", "raised"}
		}
		parts := []string{"unused"}
		if i == 0 || b[6+i]&8 != 0 {
			parts = append(parts, "icon")
		}
		if b[6+i]&16 != 0 {
			parts = append(parts, "track")
		}
		c.hosts = append(c.hosts, SparseHost{Subject: identity, Allowed: State(b[3+i]) & (sparseFuzzStateCount - 1), Parts: parts})
	}

	color := func(b byte) string { return fmt.Sprintf("#%02x%02x%02x", b, b^0x5a, b^0xa5) }
	base := fmt.Sprintf(`
		:root { --ink: %s; color: #000; }
		.tone, #h0 { color: %s; }
		.tone { color: %s; --ink: %s; }
		button%s { --ink: %s; }
		::part(icon) { color: var(--ink); }
		#absent::part(icon) { width: 7px; }
	`, color(b[9]), color(b[10]), color(b[11]), color(b[12]), states[b[13]%8], color(b[13]))
	light := fmt.Sprintf(`
		:root { --ink: %s; }
		::part(icon) { background-color: var(--fallback, var(--ink)); }
	`, color(b[14]))
	dark := fmt.Sprintf(`
		:root { --ink: %s; }
		button%s::part(icon), label.raised::part(icon) { --ink: %s; }
		::part(icon) { color: var(--ink); }
		::part(track) { color: %s; }
	`, color(b[15]), states[b[14]%8], color(b[14]), color(b[13]))
	c.sources = [3][]Source{{{"base.css", base}}, {{"light.css", light}}, {{"dark.css", dark}}}

	// A second source can add a competing group to any layer. The matching
	// branch can vary in identity, specificity, state, and target kind.
	selectors := [...]string{"button", "label", "#h1", "#h2", ".tone", "button.raised", "#h0.tone", "#absent"}
	parts := [...]string{"", "::part(icon)", "::part(track)", "::part(unsupported)"}
	extra := fmt.Sprintf("%s%s%s, %s%s { color: %s; width: %dpx; }",
		selectors[b[9]%8], states[b[10]%8], parts[b[11]%4],
		selectors[b[12]%8], parts[b[13]%4], color(b[15]), 1+b[14]%30)
	layer := b[15] % 3
	c.sources[layer] = append(c.sources[layer], Source{"extra.css", extra})

	invalid := [...]string{
		"",
		`button { color: #fff`,
		`label > button {}`,
		`#absent { unknown: 1; }`,
		`#absent::part(icon) { color: nope; }`,
		`#absent { color: var(--ink); }`,
		`#h0::part(icon) { color: var(--missing); }`,
	}
	if mode := b[0] % 16; int(mode) < len(invalid) && mode != 0 {
		c.invalid = true
		layer := b[1] % 3
		c.sources[layer] = append(c.sources[layer], Source{"invalid.css", invalid[mode]})
	}
	return c
}

func (c sparseFuzzCase) compare(t *testing.T) {
	t.Helper()
	type target struct {
		host  int
		state State
		part  string
	}
	var targets []target
	subjects := []Subject{{Root: true}}
	// Use every exact state and legal part of the original host, with no
	// selector inspection, state projection, or sparse registry helpers.
	for i, host := range c.hosts {
		for state := range State(sparseFuzzStateCount) {
			if state&^host.Allowed != 0 {
				continue
			}
			for _, part := range append([]string{""}, host.Parts...) {
				s := host.Subject
				s.Part = part
				s.Hover = state&StateHover != 0
				s.Focus = state&StateFocus != 0
				s.Active = state&StateActive != 0
				s.Disabled = state&StateDisabled != 0
				s.Checked = state&StateChecked != 0
				s.Selected = state&StateSelected != 0
				subjects = append(subjects, s)
				targets = append(targets, target{i, state, part})
			}
		}
	}
	registry, err := NewRegistry(subjects)
	if err != nil {
		t.Fatalf("dense registry: %v", err)
	}
	base, light, dark := c.sources[0], c.sources[1], c.sources[2]
	plan, sparseErr := CompileSparse(c.hosts, base, light, dark)
	var dense [2]*Styles
	var denseErr error
	for theme, variant := range [2][]Source{light, dark} {
		dense[theme], err = Compile(registry, base, variant)
		if denseErr == nil {
			denseErr = err
		}
	}
	if (denseErr != nil) != c.invalid || (sparseErr != nil) != (denseErr != nil) {
		t.Fatalf("invalid fixture=%t: sparse error=%v, dense error=%v; hosts=%+v sources=%+v",
			c.invalid, sparseErr, denseErr, c.hosts, c.sources)
	}
	if denseErr != nil {
		if plan != nil || errors.Is(sparseErr, ErrSparseLimit) || !strings.HasSuffix(sparseErr.Error(), denseErr.Error()) {
			t.Fatalf("sparse plan=%v, error=%v; want dense diagnostic %v and no plan", plan, sparseErr, denseErr)
		}
		return
	}
	if plan == nil {
		t.Fatal("successful sparse compilation returned no plan")
	}
	for theme, want := range dense {
		got := plan.Styles(Theme(theme))
		if got == nil {
			t.Fatalf("palette %d missing", theme)
		}
		gotRoot, found := got.Style(0)
		wantRoot, _ := want.Style(0)
		if !found || !reflect.DeepEqual(gotRoot, wantRoot) {
			t.Fatalf("palette %d root: got %+v, want %+v", theme, gotRoot, wantRoot)
		}
		for i, target := range targets {
			index, ok := plan.Lookup(target.host, target.state, target.part)
			// Track is only targeted by dark or the optional group, but unused
			// is never targeted in either palette and must not alias the host.
			if !ok || index < -1 || index == 0 || (index == -1) != (target.part == "unused") {
				t.Fatalf("palette %d target %+v: invalid lookup (%d, %t)", theme, target, index, ok)
			}
			gotStyle, found := got.Style(index)
			wantStyle, _ := want.Style(i + 1)
			if found != (index >= 0) || !reflect.DeepEqual(gotStyle, wantStyle) {
				t.Fatalf("palette %d target %+v at %d: got %+v, want %+v; hosts=%+v sources=%+v",
					theme, target, index, gotStyle, wantStyle, c.hosts, c.sources)
			}
		}
	}
}
