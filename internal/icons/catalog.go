package icons

// Icon is one named glyph in the Prism icon catalog.
type Icon struct {
	Name string
	Rune rune
}

// Window and navigation icons.
const (
	IconClose        = '\uf00d'
	IconMinimize     = '\uf2d1'
	IconMaximize     = '\uf2d0'
	IconRestore      = '\uf2d2'
	IconSearch       = '\uf002'
	IconMenu         = '\uf0c9'
	IconSettings     = '\uf013'
	IconHome         = '\uf015'
	IconFolder       = '\uf07b'
	IconFolderOpen   = '\uf07c'
	IconFile         = '\uf15b'
	IconFileText     = '\uf15c'
	IconCopy         = '\uf0c5'
	IconOpenExternal = '\uf08e'
)

// Disclosure, editing, and data icons.
const (
	IconChevronDown      = '\uf078'
	IconChevronUp        = '\uf077'
	IconChevronLeft      = '\uf053'
	IconChevronRight     = '\uf054'
	IconEllipsis         = '\uf141'
	IconEllipsisVertical = '\uf142'
	IconCheck            = '\uf00c'
	IconPlus             = '+'
	IconMinus            = '\uf068'
	IconSort             = '\uf0dc'
	IconFilter           = '\uf0b0'
	IconGrid             = '\uf009'
	IconList             = '\uf03a'
	IconSliders          = '\uf1de'
)

// Status and content icons.
const (
	IconInfo       = '\uf05a'
	IconWarning    = '\uf071'
	IconError      = '\uf057'
	IconSuccess    = '\uf058'
	IconCircle     = '\uf111'
	IconCircleHalf = '\uf042'
	IconImage      = '\uf03e'
	IconChart      = '\ue473'
	IconTable      = '\uf0ce'
	IconUser       = '\uf007'
	IconBell       = '\uf0f3'
	IconPalette    = '\uf53f'
	IconArrowUp    = '\uf062'
	IconArrowDown  = '\uf063'
	IconArrowLeft  = '\uf060'
	IconArrowRight = '\uf061'
)

// Catalog lists every icon exposed by this package. Names are stable Prism
// identifiers; runes are Unicode codepoints in FontTTF.
var Catalog = [...]Icon{
	{Name: "close", Rune: IconClose},
	{Name: "minimize", Rune: IconMinimize},
	{Name: "maximize", Rune: IconMaximize},
	{Name: "restore", Rune: IconRestore},
	{Name: "search", Rune: IconSearch},
	{Name: "menu", Rune: IconMenu},
	{Name: "settings", Rune: IconSettings},
	{Name: "home", Rune: IconHome},
	{Name: "folder", Rune: IconFolder},
	{Name: "folder-open", Rune: IconFolderOpen},
	{Name: "file", Rune: IconFile},
	{Name: "file-text", Rune: IconFileText},
	{Name: "copy", Rune: IconCopy},
	{Name: "open-external", Rune: IconOpenExternal},
	{Name: "chevron-down", Rune: IconChevronDown},
	{Name: "chevron-up", Rune: IconChevronUp},
	{Name: "chevron-left", Rune: IconChevronLeft},
	{Name: "chevron-right", Rune: IconChevronRight},
	{Name: "ellipsis", Rune: IconEllipsis},
	{Name: "ellipsis-vertical", Rune: IconEllipsisVertical},
	{Name: "check", Rune: IconCheck},
	{Name: "plus", Rune: IconPlus},
	{Name: "minus", Rune: IconMinus},
	{Name: "sort", Rune: IconSort},
	{Name: "filter", Rune: IconFilter},
	{Name: "grid", Rune: IconGrid},
	{Name: "list", Rune: IconList},
	{Name: "sliders", Rune: IconSliders},
	{Name: "info", Rune: IconInfo},
	{Name: "warning", Rune: IconWarning},
	{Name: "error", Rune: IconError},
	{Name: "success", Rune: IconSuccess},
	{Name: "circle", Rune: IconCircle},
	{Name: "circle-half", Rune: IconCircleHalf},
	{Name: "image", Rune: IconImage},
	{Name: "chart", Rune: IconChart},
	{Name: "table", Rune: IconTable},
	{Name: "user", Rune: IconUser},
	{Name: "bell", Rune: IconBell},
	{Name: "palette", Rune: IconPalette},
	{Name: "arrow-up", Rune: IconArrowUp},
	{Name: "arrow-down", Rune: IconArrowDown},
	{Name: "arrow-left", Rune: IconArrowLeft},
	{Name: "arrow-right", Rune: IconArrowRight},
}
