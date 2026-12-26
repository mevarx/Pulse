# Pulse Widgets

Zero-dependency, zero-global, zero-idle-tick everyday TUI components styled on Pulse's true-black obsidian theme (`#050505` + coral `#ff7b54` / gold `#fbbf24` / orchid `#c084fc` / emerald `#4ade80`).

Run the interactive workbench:

```bash
go run ./examples/widgets
```

---

## `ProgressBar` (`widget/progress.go`)

8-level sub-cell fractional blocks (`▏▎▍▌▋▊▉█`), half-block, line-rail, and solid modes with perceptual CIELAB gradients, Fluent cubic-bezier easing (`clock.Transition`), and indeterminate shimmer — zero idle ticks once settled.

![ProgressBar widget demo](../../assets/widget-progress.gif)

---

## `FilePicker` (`widget/filepicker.go`)

Pure-stdlib directory browser with breadcrumb header, extension/hidden/item badges, inline `/` live search filter, `.` hidden-file toggle, parent cursor/scroll history, symlink inspection, and aligned human-readable sizes.

![FilePicker widget demo](../../assets/widget-filepicker.gif)

---

## `Stopwatch` & `Timer` (`widget/clock.go`)

Deterministic `FrameContext.Now` clocks (zero leaked `time.Now()` tickers), live status badges, split lap history, and countdown urgency bar shifting `primary` → `warning` → `error` with single-shot `OnTimeout`.

![Stopwatch and Timer widget demo](../../assets/widget-clocks.gif)

---

## `Paginator` (`widget/paginator.go`)

Dots, arabic badge, and sub-cell progress rail modes with safe slice bounds helpers (`SetTotalItems`, `GetSliceBounds`, `ItemsOnPage`) and automatic fallback when dot count exceeds available width.

![Paginator widget demo](../../assets/widget-paginator.gif)

---

## `HelpBar` (`widget/help.go`)

Compact themed keycap footer rendered directly from `*pulse.KeyMap`, graceful right truncation with `…`, and a floating Liquid Glass multi-column cheat-sheet modal (`Layer`).

![HelpBar widget demo](../../assets/widget-help.gif)

---

## `Tabs` (`widget/tabs.go`)

Keyboard-navigable tab bar (`left/right/h/l`, `tab/shift+tab`, `home/end`, `1-9`) with badges, disabled tabs, horizontal overflow scrolling (`‹`/`›`), a Primary active pill, and a Fluent cubic-bezier underline that slides between tabs. Arms zero idle ticks once the indicator settles.

![Tabs widget demo](../../assets/widget-tabs.gif)

---

## `CommandPalette` (`widget/palette.go`, `widget/fuzzy.go`)

Fuzzy-searchable command launcher (`FuzzyMatch` ranks boundary, camelCase, and consecutive matches) with key-hint pills, matched-character highlighting, disabled-command skipping, `Run`/`OnRun`/`OnClose` callbacks, inline rendering, and a Liquid Glass modal `Layer`. Press `Ctrl+P` in the workbench to try it.

![CommandPalette widget demo](../../assets/widget-palette.gif)
