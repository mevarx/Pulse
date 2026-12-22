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
