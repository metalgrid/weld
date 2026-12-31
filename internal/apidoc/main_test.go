package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReference(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"control.go": `// Package control shows a [Button] and [github.com/metalgrid/weld/ui.Element].
package control

type metadata struct{}
// SetName changes the label.
func (*metadata) SetName(name string) {}
func (*metadata) hidden() {}
type base struct { metadata }
// Button starts an action.
type Button struct {
 base
 // Label is the caption.
 Label string
 secret string
}
// NewButton returns a button.
func NewButton() *Button { return nil }
`,
		"example_test.go": `package control_test
import "fmt"
func ExampleButton() { fmt.Println("button") }
func ExampleNewButton() {
 // Keep this explanation.
 fmt.Println(message())
 // A tab in this literal is data.
 _ = ` + "`first\n\tsecond`" + `
 // Output: ok
}
func message() string { return "ok" }
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	page, err := render(dir, "example.org/control")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[Button](#Button)", `name="Button.SetName"`, "SetName changes the label.", "Label is the caption.", "[NewButton](#NewButton)", "Output:", "ui.md#Element", "// Keep this explanation.", "func message()", "first\n\tsecond"} {
		if !strings.Contains(page.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, private := range []string{"secret", "hidden", "return nil", "type metadata", "// Output:"} {
		if strings.Contains(page.String(), private) {
			t.Errorf("unexpected %q", private)
		}
	}
}
