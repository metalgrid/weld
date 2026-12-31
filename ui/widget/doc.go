// Package widget provides retained desktop UI controls that implement
// [ui.Element]. It includes display elements, buttons, choice controls,
// editors, collections, and containers. Widgets handle layout, emit paint
// commands, and respond to routed input; they do not create native windows.
//
// # Constructing and using widgets
//
// Give each routed element a stable, nonempty [ui.ID] that is unique in the
// tree. Keep the widget pointer returned by its constructor: layout caches
// geometry used by painting and input handling. Start with [DefaultStyle]
// and customize it as needed. When driving an element directly, check the
// error from Layout before painting. For example, a button can be laid out
// with deterministic text metrics and painted to a [ui.PaintContext] without
// opening a window.
//
// # Control state
//
// Stateful controls generally take a pointer to a separate state value.
// Keep that value in the application if it needs to read or change the
// control's value. This state is distinct from router-owned interaction
// metadata such as hover and focus. Update widgets, their state, and their
// themes on the UI thread.
//
// Check each state type's initialization contract: [CheckboxState] starts
// unchecked at its zero value, but use [NewListState] or [NewDropdownState]
// to start with no selection. Distinct checkboxes can share a [CheckboxState],
// and related radios can share a [RadioGroupState]. Use a separate
// [DocumentState] for each [TextArea]. Changing a checkbox or list through
// its state setter does not invoke the control's input callback. Editor
// selections use UTF-8 byte offsets at extended grapheme boundaries, not
// rune indexes; see [TextState.SetSelection] and [DocumentState.SetSelection].
//
// # CSS themes
//
// Use [LoadFileTheme] for trusted local CSS files or [LoadThemeFS] for a
// trusted application file system. Both take a common stylesheet and light
// and dark variants, then attach the compiled theme to the elements passed
// explicitly. Set selector classes before attaching the theme. Weld CSS
// supports a subset of CSS; what can be styled depends on the widget and
// its named parts. For example, button#save.primary targets a button with
// ID "save" and class "primary".
//
// Use ordinary Layout to apply an attached theme. [FileTheme.SetDark]
// switches palettes without reading files; [FileTheme.Reload] rereads CSS
// without changing the registered elements or selector identities. Lay out
// again after either succeeds. [FileTheme.HostStyle] is a preview limited
// to the properties represented by [Style], not the full CSS result. On
// widgets that provide LayoutResolved, that method takes an explicit style
// for the call instead of the attached theme.
//
// To style custom drawing, register [StyleSubject] values through
// [ThemeOptions] and read the palette using [FileTheme.Styles]. A
// [StyleFrame] looks up custom hosts and named parts by key and state.
// Unlike HostStyle for a widget, its [ResolvedStyle] values contain CSS
// declarations without widget defaults.
package widget
