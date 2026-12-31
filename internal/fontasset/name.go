package fontasset

import (
	"strings"
	"unicode/utf8"

	"github.com/metalgrid/weld/internal/icons"
)

const (
	Regular = "go-regular"
	Mono    = "go-mono"
)

// Builtin reports whether the renderer supplies this face without registration.
func Builtin(name string) bool {
	return name == "" || name == Regular || name == Mono || name == icons.FontIdentifier
}

// ValidName excludes built-ins and filesystem names from application registration.
func ValidName(name string) bool {
	return !Builtin(name) && utf8.ValidString(name) && strings.TrimSpace(name) != "" && !strings.ContainsAny(name, ":/\\\x00")
}
