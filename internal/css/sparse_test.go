package css

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestSparseOptionalParts(t *testing.T) {
	hosts := []SparseHost{
		{Subject: Subject{Type: "list", ID: "one", Classes: []string{"items"}}, Allowed: StateFocus, Parts: []string{"fixed"}, OptionalParts: []string{"row", "other"}},
		{Subject: Subject{Type: "list", ID: "two", Classes: []string{"items"}}, OptionalParts: []string{"row"}},
	}
	base := []Source{{"base.css", `#one::part(other) {} list::part(fixed) {}`}}
	dark := []Source{{"dark.css", `list:focus.items::part(row), #missing::part(other) { color: #123; }`}}
	plan, err := CompileSparse(hosts, base, nil, dark)
	if err != nil {
		t.Fatal(err)
	}
	if index, ok := plan.Lookup(0, StateFocus, "row"); !ok || index < 0 {
		t.Fatalf("focused row = %d, %t; want a registered target", index, ok)
	}
	if index, ok := plan.Lookup(0, 0, "fixed"); !ok || index != -1 {
		t.Fatalf("unused fixed part = %d, %t; want a legal part without a target", index, ok)
	}
	for _, part := range []struct {
		host int
		name string
	}{{0, "other"}, {1, "row"}} {
		if index, ok := plan.Lookup(part.host, 0, part.name); ok || index != -1 {
			t.Fatalf("untargeted optional part = %d, %t; want no target", index, ok)
		}
	}
	parts, err := DenseFallbackParts(hosts, base, nil, dark)
	if err != nil || !reflect.DeepEqual(parts, [][]string{{"row"}, nil}) {
		t.Fatalf("DenseFallbackParts() = %v, %v; want only the first host's row", parts, err)
	}
}

func TestSparseRanksMatchingSelectorsAndRepeatedTests(t *testing.T) {
	host := SparseHost{
		Subject: Subject{Type: "button", ID: "save", Classes: []string{"primary"}},
		Allowed: StateHover | StateFocus,
	}
	base := []Source{{"specificity.css", `
		.primary, #save { width: 10px; }
		button.primary { width: 20px; }
		.primary, #other { height: 10px; }
		button.primary { height: 20px; }
		.primary.primary { margin: 1px 2px; margin-left: 9px; }
		button.primary { margin: 3px; }
		:hover:hover:focus { padding: 4px; }
		button:hover:focus { padding: 5px; }
		button { gap: 6px; }
		button { gap: 7px; }
	`}}
	plan, err := CompileSparse([]SparseHost{host}, base, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	index, ok := plan.Lookup(0, StateHover|StateFocus, "")
	if !ok {
		t.Fatal("combined interaction state was not registered")
	}
	style, ok := plan.Styles(ThemeLight).Style(index)
	if !ok {
		t.Fatal("combined interaction state has no style")
	}
	for name, px := range map[propertySlot]float32{
		"width": 10, "height": 20, "margin-top": 1, "margin-right": 2,
		"margin-left": 9, "padding-top": 4, "gap": 7,
	} {
		if got := style.values[name]; got != (lengthValue{px: px}) {
			t.Errorf("%s = %v, want %gpx", name, got, px)
		}
	}
}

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
		{Subject: Subject{Type: "button", ID: "pin", Classes: []string{"base", "extra"}}, Allowed: allSparseStates, Parts: icon},
		{Subject: Subject{Type: "button", ID: "first", Classes: []string{"base"}}, Allowed: allSparseStates, Parts: icon},
		{Subject: Subject{Type: "button", ID: "second", Classes: []string{"extra", "base", "base"}}, Allowed: allSparseStates &^ StateActive, Parts: []string{"icon"}},
		{Subject: Subject{Type: "button", ID: "first", Classes: []string{"base"}}, Allowed: StateHover, Parts: icon},
		{Subject: Subject{Type: "label"}, Allowed: StateFocus, Parts: []string{"unused"}},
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
	reloader, err := NewReloader(dense, ThemeLight)
	if err != nil {
		t.Fatal(err)
	}
	const path = "themes/controls.css"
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
		for i, role := range [...]string{"base", "light", "dark"} {
			t.Run(role+"/"+tc.css, func(t *testing.T) {
				var sources [3][]Source
				sources[i] = []Source{{path, "\n  " + tc.css}}
				denseErr := reloader.Reload(sources[0], sources[1], sources[2])
				plan, err := CompileSparse([]SparseHost{host}, sources[0], sources[1], sources[2])
				if plan != nil || err == nil || denseErr == nil || !strings.Contains(denseErr.Error(), tc.message) || err.Error() != denseErr.Error() {
					t.Fatalf("sparse: %v, dense: %v; want matching %q diagnostic", err, denseErr, tc.message)
				}
				got, ok := errors.AsType[*ParseDiagnostic](err)
				want, denseOK := errors.AsType[*ParseDiagnostic](denseErr)
				if !ok || !denseOK || got.Name != path || got.Line != 2 || got.Column != want.Column || got.Span != want.Span {
					t.Fatalf("sparse diagnostic: %+v, dense diagnostic: %+v", got, want)
				}
				if errors.Is(err, ErrSparseLimit) {
					t.Fatalf("validation error classified as sparse limit: %v", err)
				}
			})
		}
	}
}

func sparseScale() ([]SparseHost, []Source) {
	hosts := make([]SparseHost, 0, 1300)
	for i := range 1000 {
		hosts = append(hosts, SparseHost{Subject: Subject{Type: "button", ID: fmt.Sprintf("b%d", i)}, Allowed: allSparseStates, Parts: []string{"unused"}})
	}
	for i := range 200 {
		hosts = append(hosts, SparseHost{Subject: Subject{Type: "label", ID: fmt.Sprintf("l%d", i)}})
	}
	for i := range 100 {
		hosts = append(hosts, SparseHost{Subject: Subject{Type: "switch", ID: fmt.Sprintf("s%d", i)}, Allowed: allSparseStates, Parts: []string{"track", "thumb", "unused"}})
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

func TestSparseLimitCanBeDenseValid(t *testing.T) {
	const rule = "a,b,c,d,e {}\n"
	const path = "themes/shared.css"
	base := []Source{{path, strings.Repeat(rule, MaxRules)}}
	dense, err := NewRegistry([]Subject{{Root: true}, {Type: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Compile(dense, base, nil); err != nil {
		t.Fatalf("the captured sources must compile with the dense registry: %v", err)
	}
	plan, err := CompileSparse([]SparseHost{{Subject: Subject{Type: "a"}}}, base, nil, nil)
	if plan != nil || !errors.Is(err, ErrSparseLimit) {
		t.Fatalf("got plan=%v, error=%v; want only a sparse limit error", plan != nil, err)
	}
	line := maxSparseSelectors/5 + 1
	want := fmt.Sprintf("%s:%d:1: sparse selector count limit exceeded", path, line)
	diagnostic, ok := errors.AsType[*ParseDiagnostic](err)
	if !ok || diagnostic.Name != path || diagnostic.Line != line || diagnostic.Column != 1 || err.Error() != want {
		t.Fatalf("got diagnostic %v, want %s", err, want)
	}
}

func TestSparseDoesNotClassifyDenseWorkLimit(t *testing.T) {
	var css strings.Builder
	hosts := make([]SparseHost, 640)
	for i := range hosts {
		id := fmt.Sprintf("id%d", i)
		hosts[i].Subject = Subject{Type: "knob", ID: id}
		// Each ID forces a separate representative without costly projection.
		fmt.Fprintf(&css, "#%s { width: 1px; }\n", id)
	}
	css.WriteString("knob {")
	css.WriteString(strings.Repeat("width:1px;", 1024))
	css.WriteByte('}')
	plan, err := CompileSparse(hosts, []Source{{"work.css", css.String()}}, nil, nil)
	if plan != nil || err == nil || !strings.Contains(err.Error(), "cascade work limit exceeded") || errors.Is(err, ErrSparseLimit) {
		t.Fatalf("got plan=%v, error=%v; want a non-sparse cascade work error", plan != nil, err)
	}
}

func TestSparseBounds(t *testing.T) {
	var byID strings.Builder
	var exhaustive []SparseHost
	for i := range 17 {
		fmt.Fprintf(&byID, "#id%d { color: #f00; }\n", i)
		exhaustive = append(exhaustive, SparseHost{Subject: Subject{ID: fmt.Sprintf("id%d", i)}, Allowed: allSparseStates})
	}
	class := strings.Repeat("q", maxSparseNameBytes/MaxSparseHosts)
	expensive := make([]SparseHost, MaxSparseHosts)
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
		name        string
		hosts       []SparseHost
		base, dark  []Source
		message     string
		sparseLimit bool
	}{
		{"hosts", make([]SparseHost, MaxSparseHosts+1), nil, nil, "host limit", true},
		{"bits", []SparseHost{{Allowed: 0x80}}, nil, nil, "unknown allowed state", false},
		{"identity", []SparseHost{{Subject: Subject{Focus: true}}}, nil, nil, "without root, part or state", false},
		{"oversized identity", []SparseHost{{Subject: Subject{ID: strings.Repeat("x", maxSubjectNameBytes+1)}}}, nil, nil, "class or name size limit", false},
		{"oversized part", []SparseHost{{Parts: []string{strings.Repeat("x", maxSubjectNameBytes+1)}}}, nil, nil, "part name size limit", false},
		{"duplicate parts", []SparseHost{{Parts: []string{"x", "x"}}}, nil, nil, "duplicate supported part", false},
		{"empty part", []SparseHost{{Parts: []string{""}}}, nil, nil, "invalid part name", false},
		{"part count", manyParts, nil, nil, "part count limit", true},
		{"names at cap", expensive, nil, nil, "", false},
		{"names over cap", tooManyNames, nil, nil, "aggregate host name size limit", true},
		{"source name", nil, []Source{{Name: strings.Repeat("x", maxSubjectNameBytes+1)}}, nil, "source name size limit", true},
		{"sources", nil, make([]Source, MaxSources), []Source{{}}, "source count limit", false},
		{"bytes", nil, []Source{{"large.css", fullSource.Text + " "}}, nil, "source byte limit", false},
		{"aggregate source bytes", nil, fullBase, []Source{{"dark.css", " "}}, "source byte limit", false},
		{"work", expensive, work, nil, "matching work limit", true},
		{"expansion", exhaustive, []Source{{"ids.css", byID.String()}}, allStates, "representative subject limit", true},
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
			if errors.Is(err, ErrSparseLimit) != tc.sparseLimit {
				t.Fatalf("errors.Is(%v, ErrSparseLimit) should be %t", err, tc.sparseLimit)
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
