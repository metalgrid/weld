# Weld public API

Start with [a counter in one window](weld.md#Run) or run the [OneWindow application](../../examples/onewindow/main.go).
See [setup](../../README.md#quick-start) for Go and SDL requirements.

| Import | Use it for |
| --- | --- |
| [`github.com/metalgrid/weld`](weld.md) | Windows, the event loop, commands and desktop services |
| [`github.com/metalgrid/weld/ui`](ui.md) | Elements, layout, drawing, events and accessibility |
| [`github.com/metalgrid/weld/ui/widget`](widget.md) | Retained controls, state, data models and CSS themes |

Open the index for [weld](weld.md#index), [ui](ui.md#index) or [widget](widget.md#index). Select a type to see its constructors and methods.
Use the public package names in your application. Some constant and error declarations show internal implementation names. Do not import those packages.

## Build a window

1. Call `runtime.LockOSThread()` from your application's `init` function.
2. Call [weld.Run](weld.md#Run) from `main` with [Options](weld.md#Options) and a build function.
3. In the build function, create controls with [DefaultStyle](widget.md#DefaultStyle) and stable, unique IDs.
4. Return a root [ui.Element](ui.md#Element), such as a [column](ui.md#NewColumn) containing a [label](widget.md#NewLabel) and a [button](widget.md#NewButton).

Weld calls the build function once. Keep references to controls or their state in callbacks.
For example, call [Label.SetText](widget.md#Label.SetText) when a button changes a count.
You do not need a render loop or a separate registration call for each control.

### Choose the right update

| Task | API and contract |
| --- | --- |
| Apply a worker result | [Window.Post](weld.md#Window.Post) queues work on the UI thread. Handle queue errors separately from errors returned by the callback. See [Progress](../../examples/progress). |
| Replace the tree | Call [Window.SetRoot](weld.md#Window.SetRoot) inside that window's posted callback. Do not mutate tree membership during input dispatch. |
| Handle keyboard input | [Window.RequestFocus](weld.md#Window.RequestFocus), [Window.ShortcutsFor](weld.md#Window.ShortcutsFor) and [Command](weld.md#Command) |
| Confirm unsaved changes | [Window.RequestClose](weld.md#Window.RequestClose) invokes the close policy. [Window.Close](weld.md#Window.Close) bypasses it. See [CloseRequest.Resolve](weld.md#CloseRequest.Resolve). |
| Open independent windows | [RunApp](weld.md#RunApp) and [Application.NewWindow](weld.md#Application.NewWindow). See [Multiwindow](../../examples/multiwindow). |

## Choose a control

| Need | Start here |
| --- | --- |
| Display text | [Label](widget.md#Label) for a single line or [Paragraph](widget.md#Paragraph) for wrapping |
| Edit text | [TextState](widget.md#TextState) with [InputBox](widget.md#InputBox) or [PasswordBox](widget.md#PasswordBox). Use a separate [DocumentState](widget.md#DocumentState) per multiline [TextArea](widget.md#TextArea). |
| Choose a value | [Checkbox](widget.md#Checkbox), [Switch](widget.md#Switch), [RadioGroup](widget.md#RadioGroup), [Dropdown](widget.md#Dropdown) or [Slider](widget.md#Slider) |
| Navigate content | [Tabs](widget.md#Tabs), [Tree](widget.md#Tree), [List](widget.md#List) and [ScrollView](widget.md#ScrollView) |
| Show a small table | [NewDataTable](widget.md#NewDataTable) accepts rows of strings. |
| Browse large collections | Supply a [RowModel](widget.md#RowModel) to [NewVirtualList](widget.md#NewVirtualList) or [NewVirtualTable](widget.md#NewVirtualTable). |
| Edit, sort or resize columns | [Table](widget.md#Table) with [TableOptions](widget.md#TableOptions). See [Data Browser](../../examples/databrowser). |
| Present a dialog or menu | [OverlayHost](widget.md#OverlayHost), [Anchor](widget.md#Anchor), [Popover](widget.md#Popover) and [Menu](widget.md#Menu). See [Desktop](../../examples/desktop). |

## Style and draw

- **Layout:** [Constraints](ui.md#Constraints), [Container](ui.md#Container), [Grid](ui.md#Grid) and [Coordinates](ui.md#Coordinates). Use [logical units](../layout.md), not physical pixels.
- **CSS:** [LoadFileTheme](widget.md#LoadFileTheme) reads files. [LoadThemeFS](widget.md#LoadThemeFS) accepts an application filesystem. [Reload](widget.md#FileTheme.Reload) keeps the last good theme on failure.
- **Motion:** use [transitions](../styling.md#paint-transitions) for state changes and [keyframes](../styling.md#paint-keyframes) for sequences. See [Window.SetReducedMotion](weld.md#Window.SetReducedMotion).
- **Assets:** register [fonts](ui.md#LoadFontFS) and [nine-slice skins](ui.md#NewNineSlice) with [ThemeOptions](widget.md#ThemeOptions). Pass the same font map to [weld.Options](weld.md#Options) through its Fonts field. See [Enamel](../../examples/nineslice).
- **Animated images:** share a decoded [Animation](ui.md#Animation) between independent [players](widget.md#AnimatedImage). See [animated images](../images.md#animated-images).
- **Custom drawing:** use [PaintContext](ui.md#PaintContext), [Path](ui.md#Path) and [Image](ui.md#Image). Get a CSS snapshot with [FileTheme.Styles](widget.md#FileTheme.Styles). See [Drawing](../../examples/drawing) and [Stillwater Station](../../examples/customstyles).
- **Custom controls:** implement [Element](ui.md#Element). Expose child routing with [InputChildrenProvider](ui.md#InputChildrenProvider) and semantics with [AccessibilityProvider](ui.md#AccessibilityProvider). See [accessibility](../accessibility.md).

## Connect to the desktop

Use [RunAppWithOptions](weld.md#RunAppWithOptions) for application identity.
See the [runtime guide](../runtime.md) for platform support and service availability.

- [File picker](weld.md#Window.PickFile) and [directory picker](weld.md#Window.PickDirectory)
- [DragSource](widget.md#DragSource), [DropTarget](widget.md#DropTarget) and [DragOffer](ui.md#DragOffer)
- [Tray](weld.md#Application.SetTray) and [notifications](weld.md#Application.Notify)

## Look up a symbol locally

From the repository root:

```sh
go doc . Window.Post
go doc ./ui PaintContext
go doc ./ui/widget TableOptions
```

The package pages come from Go comments and examples. Edit the source, not the generated pages.
Run the following commands from the module root. The tests compile all examples and run those with expected output.

```sh
go test -count=1 -run '^Example' . ./ui ./ui/widget
go run ./internal/apidoc
go run ./internal/apidoc -check
```
