<div align="center">

# Pulse

[![CI](https://github.com/mevarx/Pulse/actions/workflows/ci.yml/badge.svg)](https://github.com/mevarx/Pulse/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/mevarx/Pulse?style=flat&color=ff7b54&label=release)](https://github.com/mevarx/Pulse/releases)
[![Go Version](https://img.shields.io/github/go-mod/go-version/mevarx/Pulse?style=flat&color=4ade80)](https://go.dev/dl/)
[![Go Reference](https://pkg.go.dev/badge/github.com/mevarx/Pulse.svg)](https://pkg.go.dev/github.com/mevarx/Pulse)
[![Zero Charm Deps](https://img.shields.io/badge/deps-stdlib%20%2B%20x%2Fsys%20%2B%20x%2Fterm-c084fc?style=flat)](#architecture)
[![License](https://img.shields.io/badge/license-MITNC--1.0-fbbf24?style=flat)](LICENSE)

A clean-room Go TUI framework with a zero-allocation 2D cell buffer, minimal DEC 2026 diff renderer, Liquid Glass overlays, deterministic 20 fps clock (`0` idle ticks), and **zero Charm dependencies** in the root module.

</div>

---

## Showcase

### Interactive Agent Harness — [`examples/demo`](examples/demo)
![Pulse interactive demo showcase](assets/demo-showcase.gif)

### Apps — [`sysmon`](examples/sysmon) & [`packager`](examples/packager)
| Live System Monitor | Concurrent Build Pipeline |
| :---: | :---: |
| ![Pulse sysmon](assets/demo-sysmon.png) | ![Pulse packager](assets/demo-packager.png) |

### PS1 DOOM Fire — [`examples/doomfire`](examples/doomfire)
![Pulse doomfire — 2x3 Sextant fire with frosted Liquid Glass HUD](assets/demo-doomfire.png)

### Everyday UI Kit — [`examples/widgets`](examples/widgets)

Pure-stdlib replacements with themed keycaps, 8-level sub-cell bars, Fluent easing, and zero idle ticks. See [`examples/widgets/README.md`](examples/widgets/README.md) for API details.

| `ProgressBar` | `FilePicker` |
| :---: | :---: |
| ![ProgressBar](assets/widget-progress.gif) | ![FilePicker](assets/widget-filepicker.gif) |

| `Stopwatch` & `Timer` | `Paginator` |
| :---: | :---: |
| ![Stopwatch and Timer](assets/widget-clocks.gif) | ![Paginator](assets/widget-paginator.gif) |

| `HelpBar` (Compact Keycaps + Liquid Glass Cheat-Sheet) | `Tabs` (Animated Indicator + Badges) |
| :---: | :---: |
| ![HelpBar](assets/widget-help.gif) | ![Tabs](assets/widget-tabs.gif) |

| `CommandPalette` (Fuzzy Search + Key Hints + Liquid Glass) |
| :---: |
| ![CommandPalette](assets/widget-palette.gif) |

### Sub-Cell Art & Dithering — [`examples/artdemo`](examples/artdemo)

| Perlin FBM Wave (`bayer8`, `oled-mono`) | Perlin FBM Wave (`blue-noise`, `midnight`) |
| :---: | :---: |
| ![Dither wave Bayer 8x8](assets/demo-dither-wave.png) | ![Dither wave Blue Noise](assets/demo-dither-wave-blue-noise.png) |

![4x8 shape-matching ASCII backlit night landscape](assets/demo-shape-ascii-silhouette.png)

> Full gallery — themes (`midnight`, `oled-mono`, `dawn`), modals, `4×8` ASCII torus, and metaballs — lives in **[`examples/README.md`](examples/README.md)**.

---

## Key Capabilities

- **Rendering (`gfx`)**: Flat 2D cell buffer with wide CJK/emoji repair, `SubView` clipping, CIELAB perceptual gradients, Liquid Glass materiality (`Solid`/`Clear`/`Blurred`/`Glass`), and `0 B/op` ANSI diffing (`\x1b[?2026h`…`\x1b[?2026l`).
- **Art & Dithering (`gfx`)**: `HalfBlock` (`W×2H`), `Sextant` (`2W×3H`), `Braille` (`2W×4H`), `Quad` (`2W×2H`), `4×8` shape-matching ASCII, 13 dithering kernels (`Bayer2`/`4`/`8`, `BlueNoise`, `Halftone`, `Lines`, `Crosshatch`, `IGN`, `Floyd-Steinberg`, `Atkinson`, `Jarvis`, `Stucki`, `None`), and interactive Perlin FBM `DrawDitherWave`.
- **Widgets (`widget`)**: `ProgressBar`, `FilePicker`, `Stopwatch`, `Timer`, `Paginator`, `HelpBar`, `Tabs` (animated sliding indicator, badges, overflow scrolling), fuzzy `CommandPalette` (Liquid Glass `Layer`), `Text`, `Spinner`, `StatusBar`, `Toast`, `TextInput`, `TextArea`, `FilterList`, `Table`, `Tree`, `Markdown`, `Viewport`, `Modal`, `ApprovalModal`, `DiffView`, `Banner`, `ArtBox`, `ImageView`, `Sparkline`.
- **Runtime & Safety (`pulse`, `clock`, `cache`, `layout`, `theme`, `term`)**:
  - `OverlayStack` (`PriorityPreempt`), `InputGrace` accidental-input guard, 5-tier `FocusRouter`, Z-ordered `HitMap`.
  - Zero-idle-tick 20 fps clock, Fluent cubic-bezier easing (`FluentOut`/`FluentInOut`/`FluentSnap`), value-keyed `BlockCache`, exact integer `SplitRow`/`SplitCol`, 2D `Grid`, and `Rect.Center`/`Place` with 9-way `Anchor`.
  - Immutable non-global themes (`midnight` obsidian black default, `oled-mono`, `dawn`) with WCAG `BadgeInk` checks and JSON overrides.
  - Clean-room Unix/Windows `TTYBackend` (Kitty keyboard, SGR mouse, bracketed paste, OSC 52 clipboard) plus optional isolated [`backend/uv`](backend/uv) Ultraviolet sub-module.
- **Testing (`testkit`)**: Synchronous virtual-terminal `Harness` with controllable fake clock and zero-idle-tick assertions.

---

## Architecture

```text
github.com/mevarx/Pulse          (root go.mod: stdlib + x/sys + x/term)
├── pulse                        MVU Program, FrameContext, OverlayStack, InputGrace, FocusRouter, HitMap, KeyMap, Stream
├── term/                        Backend, TTYBackend (Unix/Windows), MemoryBackend, InputDecoder, OSC 52, Caps
├── gfx/                         Buffer, SubView, Width, Style/CIELAB, Glass, Canvases, Dither, Perlin Wave, Diff, Compositor
├── clock/                       20 fps Controller, Fluent cubic-bezier easing, Shimmer/Scramble/Reveal
├── cache/                       Generic BlockCache[K, V], Coalescer
├── layout/                      Rect (Center/Place anchors), Breakpoint/EpochTracker, SplitRow/SplitCol, Grid
├── theme/                       Theme, 28 semantic Tokens, WCAG BadgeInk, JSON overrides, Registry
├── widget/                      26 composable UI components (zero globals)
├── testkit/                     Headless virtual-terminal Harness
├── examples/                    demo, widgets, sysmon, packager, doomfire, artdemo
└── backend/uv/                  Optional isolated Ultraviolet sub-module
```

---

## Benchmarks

Measured on Linux `amd64` (12th Gen Intel Core i5-12450HX):

| Benchmark | Time / op | Bytes / op | Allocs / op |
| :--- | ---: | ---: | ---: |
| `gfx.BenchmarkDiffSingleCell` (120×40) | 33.8 µs | 0 B | 0 |
| `gfx.BenchmarkDiffFullFrame` (120×40) | 165.0 µs | 0 B | 0 |
| `gfx.BenchmarkCompositor` (120×40, 3 layers + dim) | 99.0 µs | 0 B | 0 |
| `gfx.BenchmarkApplyGlassRect` | 434.0 µs | 0 B | 0 |
| `gfx.BenchmarkDitherBayer8` | 52.9 µs | 0 B | 0 |
| `gfx.BenchmarkDitherGradientRect` | 34.1 µs | 0 B | 0 |
| `clock.BenchmarkCurveEval` | 21.7 ns | 0 B | 0 |
| `cache.BenchmarkBlockCacheLookupHit` | 0.12 ns | 0 B | 0 |

| 80×24 TrueColor Frame | `gfx.Diff` (clean-room) | `ultraviolet` (`backend/uv`) |
| :--- | ---: | ---: |
| **Full-frame paint** | **278 µs** / **0 B** / **0 allocs** | 615 µs / 6,588 B / 571 allocs |
| **Single-cell diff** | 61 µs / **0 B** / **0 allocs** | **14.3 µs** / 368 B / 26 allocs |

---

## Quickstart

```go
package main

import (
	"context"
	"log"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
)

type counter struct{ count int }

func (m counter) Init() pulse.Cmd { return nil }

func (m counter) Update(msg pulse.Msg, _ pulse.FrameContext) (pulse.Model, pulse.Cmd) {
	if k, ok := msg.(pulse.KeyMsg); ok {
		switch k.String() {
		case "ctrl+c", "q":
			return m, pulse.Quit()
		case "up", "+", "k":
			m.count++
		case "down", "-", "j":
			m.count--
		}
	}
	return m, nil
}

func (m counter) View(ctx pulse.FrameContext) pulse.View {
	buf := gfx.NewBuffer(ctx.Width, ctx.Height)
	st := ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgBase)
	buf.Clear(st)
	buf.DrawBox(2, 1, 36, 5, gfx.BorderRounded, ctx.Style(ctx.Theme.Tokens.BorderFocused, ctx.Theme.Tokens.BgBase))
	buf.WriteString(4, 3, "Pulse Counter — +/- or q", st.Bold())
	return pulse.View{Root: buf, AltScreen: true}
}

func main() {
	if err := pulse.NewProgram(counter{}).Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

### Run Demos & Tests

```bash
go run ./examples/demo      # Agent harness + Liquid Glass modals
go run ./examples/widgets   # Progress, FilePicker, Clocks, Paginator, HelpBar, Tabs, CommandPalette
go run ./examples/sysmon    # Live telemetry + sortable process table
go run ./examples/packager  # Concurrent build pipeline
go run ./examples/doomfire  # PS1 DOOM Fire (Sextant / Braille HD / ASCII)
go run ./examples/artdemo   # Sub-cell art, Perlin FBM wave & dither studio

go test -race ./...
go test -bench=. -benchmem ./gfx/... ./clock/... ./cache/...
```

## Contributing & License

See [CONTRIBUTING.md](CONTRIBUTING.md) and [AGENTS.md](AGENTS.md) for invariants and architecture rules. Licensed under [MIT + NO CLAUDE License (MITNC-1.0)](https://github.com/the-shop/mitnc) — see [LICENSE](LICENSE).
