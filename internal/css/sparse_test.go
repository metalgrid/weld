package css

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestSparseMatchesDense(t *testing.T) {
	base := []Source{{"base.css", `
		:root { --ink: #00f; color: #000; }
		.base, #pin { color: #f00; }
		.base { color: #090; --ink: #fa0; }
		button:disabled { --ink: #888; }
		button:hover::part(icon) { color: var(--ink); }
		button:checked::part(icon) { background-color: var(--ink); }
		button:active::part(unsupported) { color: #f00; }
		#other:focus { color: #fff; }
		label::part(icon) { color: #f00; }
	`}}
	light := []Source{{"light.css", `button.base::part(icon) { border-color: var(--ink); }`}}
	dark := []Source{{"dark.css", `
		:root { --ink: #fff; }
		button:selected::part(icon) { --ink: #fb0; color: var(--ink); }
		button:checked { --ink: #fab; }
	`}}
	icon := []string{"unused", "icon"}
	hosts := []SparseHost{
		{Subject{Type: "button", ID: "pin", Classes: []string{"base", "extra"}}, allSparseStates, icon},
		{Subject{Type: "button", ID: "first", Classes: []string{"base"}}, allSparseStates, icon},
		{Subject{Type: "button", ID: "second", Classes: []string{"extra", "base", "base"}}, allSparseStates &^ StateActive, []string{"icon"}},
		{Subject{Type: "button", ID: "first", Classes: []string{"base"}}, StateHover, icon},
		{Subject{Type: "label"}, StateFocus, []string{"unused"}},
	}
	plan, err := CompileSparse(hosts, base, light, dark)
	if err != nil {
		t.Fatal(err)
	}
	// Use the original exact identities and states for the dense oracle.
	// The two appearances of #first intentionally overlap at some states.
	type coords struct {
		host  int
		state State
		part  string
	}
	denseIndices := make(map[coords]int)
	subjects := []Subject{{Root: true}}
	for hi, host := range hosts {
		for state := State(0); state <= allSparseStates; state++ {
			if state&^host.Allowed != 0 {
				continue
			}
			for _, part := range append([]string{""}, host.Parts...) {
				index, found := denseIndices[coords{1, state, part}]
				if hi != 3 || !found {
					index = len(subjects)
					// Spell out state fields independently of the planner.
					s := host.Subject
					s.Part = part
					s.Hover, s.Focus = state&StateHover != 0, state&StateFocus != 0
					s.Active, s.Disabled = state&StateActive != 0, state&StateDisabled != 0
					s.Checked, s.Selected = state&StateChecked != 0, state&StateSelected != 0
					subjects = append(subjects, s)
				}
				denseIndices[coords{hi, state, part}] = index
			}
		}
	}
	dense, err := NewRegistry(subjects)
	if err != nil {
		t.Fatal(err)
	}
	for theme, variant := range [2][]Source{light, dark} {
		want, err := Compile(dense, base, variant)
		if err != nil {
			t.Fatal(err)
		}
		got := plan.Styles(Theme(theme))
		gotRoot, _ := got.Style(0)
		wantRoot, _ := want.Style(0)
		if !reflect.DeepEqual(gotRoot, wantRoot) {
			t.Fatalf("palette %d root: got %+v, want %+v", theme, gotRoot, wantRoot)
		}
		for c, denseIndex := range denseIndices {
			index, ok := plan.Lookup(c.host, c.state, c.part)
			if !ok || (index == -1) != (c.part == "unused") {
				t.Fatalf("%+v: got (%d, %t)", c, index, ok)
			}
			wantStyle, _ := want.Style(denseIndex)
			gotStyle, found := got.Style(index)
			if (index >= 0 && !found) || !reflect.DeepEqual(gotStyle, wantStyle) {
				t.Fatalf("palette %d %+v: got %+v, want %+v", theme, c, gotStyle, wantStyle)
			}
		}
	}
	shared, _ := plan.Lookup(1, StateHover, "icon")
	second, _ := plan.Lookup(2, StateHover|StateFocus, "icon")
	overlap, _ := plan.Lookup(3, StateHover, "icon")
	pin, _ := plan.Lookup(0, StateHover, "icon")
	if shared != second || shared != overlap || pin == shared {
		t.Fatalf("unexpected families: first=%d second=%d overlap=%d pin=%d", shared, second, overlap, pin)
	}
	// Root + two full families of 16 states, each with a host and icon, plus
	// one label. The hover-only #first family reuses two rows from the full one.
	if n := plan.Styles(ThemeLight).Len(); n != 66 {
		t.Fatalf("got %d representatives, want 66", n)
	}
	for _, c := range []coords{{-1, 0, ""}, {len(hosts), 0, ""}, {0, 0x80, ""}, {2, StateActive, "icon"}, {2, 0, "unused"}, {0, 0, "unsupported"}} {
		if index, ok := plan.Lookup(c.host, c.state, c.part); index != -1 || ok {
			t.Fatalf("invalid lookup %+v: got (%d, %t)", c, index, ok)
		}
	}
	// The result owns its binding data, independent of input mutations.
	icon[0], icon[1] = "x", "y"
	hosts[1] = SparseHost{}
	if index, ok := plan.Lookup(1, StateHover, "icon"); index != shared || !ok {
		t.Fatalf("mutated inputs changed lookup: got (%d, %t)", index, ok)
	}
}

func TestSparsePreservesValidation(t *testing.T) {
	host := SparseHost{Subject: Subject{Type: "button"}, Allowed: StateHover, Parts: []string{"icon"}}
	dense, err := NewRegistry([]Subject{{Root: true}, {Type: "button"}, {Type: "button", Hover: true}, {Type: "button", Part: "icon"}, {Type: "button", Hover: true, Part: "icon"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ css, message string }{
		{`label { color: var(--missing); }`, "no registered validation scope"},
		{`button:checked::part(icon) { color: var(--missing); }`, "no registered validation scope"},
		{`button::part(unknown) { color: var(--missing); }`, "no registered validation scope"},
		{`button:hover::part(icon) { color: var(--missing); }`, "undefined variable"},
		{`button:hover { --a: var(--a); }`, "variable cycle"},
		{`label { color: nope; }`, "color"},
		{`label { unknown: 1; }`, "unknown property"},
		{`label > button {}`, "combinators"},
		{`button { color: #f00`, "unexpected EOF"},
	} {
		t.Run(tc.css, func(t *testing.T) {
			variant := []Source{{"dark.css", tc.css}}
			_, denseErr := Compile(dense, nil, variant)
			plan, err := CompileSparse([]SparseHost{host}, nil, nil, variant)
			if plan != nil || err == nil || denseErr == nil || !strings.Contains(denseErr.Error(), tc.message) || !strings.HasSuffix(err.Error(), denseErr.Error()) {
				t.Fatalf("sparse: %v, dense: %v; want matching %q diagnostic", err, denseErr, tc.message)
			}
		})
	}
}

func sparseScale() ([]SparseHost, []Source) {
	hosts := make([]SparseHost, 0, 1300)
	for i := range 1000 {
		hosts = append(hosts, SparseHost{Subject{Type: "button", ID: fmt.Sprintf("b%d", i)}, allSparseStates, []string{"unused"}})
	}
	for i := range 200 {
		hosts = append(hosts, SparseHost{Subject: Subject{Type: "label", ID: fmt.Sprintf("l%d", i)}})
	}
	for i := range 100 {
		hosts = append(hosts, SparseHost{Subject{Type: "switch", ID: fmt.Sprintf("s%d", i)}, allSparseStates, []string{"track", "thumb", "unused"}})
	}
	return hosts, []Source{{"scale.css", `
		button:hover { color: #00f; }
		#b999 { color: #f00; }
		label { color: #f00; }
		switch { --fill: #090; }
		switch:focus { --fill: #fa0; }
		switch:checked::part(thumb), switch:hover::part(track) { color: var(--fill); }
	`}}
}

func TestSparseScale(t *testing.T) {
	hosts, base := sparseScale()
	plan, err := CompileSparse(hosts, base, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := plan.Styles(ThemeLight).Len(); n != 30 {
		t.Fatalf("got %d representatives, want 30", n)
	}
	for _, c := range []struct {
		host  int
		state State
		part  string
	}{{0, StateHover, ""}, {999, StateHover, ""}, {1000, 0, ""}, {1299, StateChecked, "thumb"}, {1299, StateFocus, "unused"}} {
		if n := testing.AllocsPerRun(100, func() {
			if _, ok := plan.Lookup(c.host, c.state, c.part); !ok {
				panic("lookup failed")
			}
		}); n != 0 {
			t.Fatalf("lookup %+v allocated %v times", c, n)
		}
	}
}

func TestSparseBounds(t *testing.T) {
	var byID strings.Builder
	var manySelectors strings.Builder
	var exhaustive []SparseHost
	for i := range 17 {
		fmt.Fprintf(&byID, "#id%d { color: #f00; }\n", i)
		exhaustive = append(exhaustive, SparseHost{Subject: Subject{ID: fmt.Sprintf("id%d", i)}, Allowed: allSparseStates})
	}
	for range MaxRules {
		manySelectors.WriteString("a,b,c,d,e {}\n")
	}
	class := strings.Repeat("q", maxSparseNameBytes/maxSparseHosts)
	expensive := make([]SparseHost, maxSparseHosts)
	for i := range expensive {
		expensive[i].Subject.Classes = []string{class}
	}
	tooManyNames := append([]SparseHost(nil), expensive...)
	tooManyNames[0].Subject.ID = "x"
	work := []Source{{"work.css", strings.Repeat(".qqqq { color: #f00 }\n", 20)}}
	allStates := []Source{{"states.css", `:hover, :focus, :active, :disabled, :checked, :selected { color: #f00; }`}}
	fullSource := Source{"full.css", strings.Repeat(" ", MaxSourceBytes)}
	fullBase := []Source{fullSource, fullSource, fullSource, fullSource}
	parts := make([]string, maxSparseParts)
	for i := range parts {
		parts[i] = fmt.Sprintf("part%d", i)
	}
	manyParts := make([]SparseHost, 1+maxSparseTotalParts/maxSparseParts)
	for i := range manyParts {
		manyParts[i].Parts = parts
	}
	for _, tc := range []struct {
		name       string
		hosts      []SparseHost
		base, dark []Source
		message    string
	}{
		{"hosts", make([]SparseHost, maxSparseHosts+1), nil, nil, "host limit"},
		{"bits", []SparseHost{{Allowed: 0x80}}, nil, nil, "unknown allowed state"},
		{"identity", []SparseHost{{Subject: Subject{Focus: true}}}, nil, nil, "without root, part or state"},
		{"duplicate parts", []SparseHost{{Parts: []string{"x", "x"}}}, nil, nil, "duplicate supported part"},
		{"empty part", []SparseHost{{Parts: []string{""}}}, nil, nil, "invalid part name"},
		{"part count", manyParts, nil, nil, "part count limit"},
		{"names at cap", expensive, nil, nil, ""},
		{"names over cap", tooManyNames, nil, nil, "aggregate host name size limit"},
		{"sources", nil, make([]Source, MaxSources), []Source{{}}, "source count limit"},
		{"bytes", nil, []Source{{"large.css", fullSource.Text + " "}}, nil, "source byte limit"},
		{"aggregate source bytes", nil, fullBase, []Source{{"dark.css", " "}}, "source byte limit"},
		{"selectors", nil, []Source{{"many.css", manySelectors.String()}}, nil, "selector count limit"},
		{"work", expensive, work, nil, "matching work limit"},
		{"expansion", exhaustive, []Source{{"ids.css", byID.String()}}, allStates, "representative subject limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := CompileSparse(tc.hosts, tc.base, nil, tc.dark)
			if tc.message == "" {
				if plan == nil || err != nil {
					t.Fatalf("legal input: %v", err)
				}
				return
			}
			if plan != nil || err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("got %v, want %q", err, tc.message)
			}
		})
	}
}

func BenchmarkSparsePlan(b *testing.B) {
	hosts, base := sparseScale()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := CompileSparse(hosts, base, nil, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSparseLookup(b *testing.B) {
	hosts, base := sparseScale()
	plan, err := CompileSparse(hosts, base, nil, nil)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, ok := plan.Lookup(1299, StateFocus|StateChecked, "thumb"); !ok {
			b.Fatal("lookup failed")
		}
	}
}
