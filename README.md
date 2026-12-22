# Pulse

[![CI](https://github.com/mevarx/Pulse/actions/workflows/ci.yml/badge.svg)](https://github.com/mevarx/Pulse/actions/workflows/ci.yml)

**Pulse** is a clean-room Go TUI framework inspired by Bubble Tea v2 and distilled from production AI agent harnesses (**Perrin** and **Skinner**).

It ships with a zero-allocation 2D cell buffer and minimal ANSI diff renderer, a clean-room Unix/Windows terminal backend with only `golang.org/x/sys` and `golang.org/x/term` in the root `go.mod`, deterministic overlay/focus/grace primitives, a zero-idle-tick 20 fps animation clock, value-equality render caching, non-global resolved themes, starter widgets, and a headless virtual-terminal test harness.

---

## Showcase

All visuals below are rendered directly from live `120×32` `gfx.Buffer` captures of [`examples/demo`](examples/demo) via `testkit.Harness`:

### Interactive Walkthrough — Liquid Glass Materials, Themes & Live Streaming
*Cycling `Midnight` (`MaterialGlass` → `MaterialBlurred` → `MaterialClear` → `MaterialSolid`), `OLEDMono` `PriorityPreempt` `ApprovalModal`, `Dawn` light-theme glass, 20 fps shimmer streaming, and `HitMap` click-to-focus multiline `TextArea`.*

![Pulse interactive demo showcase](assets/demo-showcase.gif)

### Midnight — `MaterialGlass` Command Palette
*Frosted Liquid Glass surface (`ApplyGlassRect`), directional TL/BR corner-light border (`DrawGlassBorder`), 2-col/1-row multiplicative drop shadow (`ApplyShadow`), and live `FilterList` over a cached transcript, `Markdown` code card, `DiffView`, `Tree` sidebar, and `TextArea` composer.*

![Pulse demo — Midnight theme with MaterialGlass Command Palette](assets/demo-midnight-glass.png)

### OLEDMono — `PriorityPreempt` Approval Modal + `InputGrace`
*High-stakes `ApprovalModal` (`PriorityPreempt`) with integrated 425 ms / 1500 ms `InputGrace`, Liquid Glass translucency over active streaming output, WCAG contrast-checked `Toast`, and 20 fps scramble/shimmer `StatusBar`.*

![Pulse demo — OLEDMono theme with PriorityPreempt ApprovalModal and InputGrace](assets/demo-oled-approval.png)

### Dawn — Light-Theme Liquid Glass, `Markdown`, `Tree` & `TextArea`
*Tuned light-surface `MaterialGlass` optics (airy translucent frost veil, softer drop shadow, subtle slate hairline + bright TL specular glint) over syntax-highlighted `Markdown`, two-band `DiffView`, collapsible workspace `Tree`, and multiline `TextArea`.*

![Pulse demo — Dawn light theme with airy MaterialGlass modal, Markdown, Tree, and TextArea](assets/demo-dawn-light.png)

### TUI Art & Dithering — `2×3` Sextant Plasma, Animated Blue Noise & `2×4` Braille HD
*Captured from [`examples/artdemo`](examples/artdemo): extruded 3D `BannerShadow` logo, temporally animated **Blue Noise 16×16** dithered `2W×3H` `SextantCanvas` plasma, **3×3 frosted-blur** `MaterialGlass` Dither Inspector with `braille-hd` (`2W×4H` dual-color) radial preview, animated `SWATCH` / `RAMP` dither bars, `BRAILLE` area-fill `Sparkline`, and keycap footer — all pure Go stdlib with `0 B/op` hot paths.*

![Pulse artdemo — Midnight theme with 3D BannerShadow, 2x3 Sextant Blue Noise plasma, 3x3 frosted glass inspector, and braille-hd radial preview](assets/demo-art-dither.png)

### `4×8` Shape-Matching ASCII & Animations — Backlit Silhouette & Metaballs
*High-detail shape-matched ASCII rendered via [`gfx/ascii_shape.go`](gfx/ascii_shape.go) using `4×8` supersampling, clean `ShapeCharsetPro`, and calibrated 6D internal + external sampling-circle vectors weighted by density and directional edge gradients, plus pure-stdlib animated GIF & procedural playback via [`widget.ASCIIPlayer`](widget/ascii_player.go).*

![Pulse artdemo — 4x8 shape-matching ASCII backlit night landscape with stars, moon, pines, and lake ripples](assets/demo-shape-ascii-silhouette.png)

![Pulse artdemo — 4x8 shape-matching ASCII animated liquid metaballs](assets/demo-shape-ascii-metaballs.png)

### 3D Z-Buffered Torus — `2×4` Dual-Color Braille HD & `4×8` Shape-Matching ASCII
*Front-facing Blinn-Phong + Fresnel rim-lit 3D torus (`DrawTorus`) in `2W×4H` dual-color Braille HD with animated Blue Noise micro-dot dithering, and in `4×8` supersampled `ShapeCharsetPro` chiaroscuro ASCII.*

![Pulse artdemo — 3D Z-buffered torus in 2x4 dual-color Braille HD with Blue Noise dithering](assets/demo-torus-braille.png)

![Pulse artdemo — 3D Z-buffered torus in 4x8 shape-matching ASCII](assets/demo-torus-ascii.png)

### Animated 8-Kernel `2×4` Braille Linear-Light Dither Comparison
*Side-by-side animated `2W×4H` dual-color Braille comparison (`DrawDitherCompare`) of `NONE`, `BAYER 8×8`, `BLUE NOISE 16`, `IGN`, `FLOYD-STEINBERG`, `JARVIS (JJN)`, `STUCKI`, and `ATKINSON` with golden-ratio temporal dithering.*

![Pulse artdemo — Live 8-kernel animated 2x4 Braille linear-light dither comparison strip](assets/demo-dither-compare.png)

---

## Core Features

- **2D Cell Grid, Liquid Glass Materiality & Zero-Alloc Diff Renderer (`gfx`)**: Flat row-major cell grid with automatic wide CJK/emoji overlap repair, clipped `SubView` viewports, perceptual CIELAB `Blend1D` gradients, terminal **Liquid Glass materiality** (`MaterialGlass`, `MaterialBlurred`, `MaterialClear`, `MaterialSolid`, directional TL/BR corner-light borders, multiplicative drop shadows, deterministic triangular frost grain, and transparent compositor blitting), and minimal CUP/SGR ANSI diffing wrapped in DEC mode 2026 synchronized output (`\x1b[?2026h`…`\x1b[?2026l`).
- **TUI Art, Sub-Cell Canvases & Dithering (`gfx`, `widget`)**: Pure-Go `HalfBlockCanvas` (`W×2H`), `BrailleCanvas` (`2W×4H`), `QuadCanvas` (`2W×2H`), and `PixelGrid` (`FromImage`); 7 dithering kernels (`DitherBayer2`/`4`/`8`, `DitherIGN`, serpentine `DitherFloydSteinberg`, `DitherAtkinson`, `DitherNone`); `RenderImageHalfBlock`/`ASCII`/`Braille`; 5-row block `Banner` typography; procedural `DrawPlasma`/`DrawContour`/`DrawWave`/`DrawShadedSphere`; plus reusable `Banner`, `ArtBox`, cached `ImageView`, and `Sparkline` widgets.
- **Dual-Backend Architecture (`term` + `backend/uv`)**:
  - Default clean-room `term.TTYBackend` (Unix raw mode + `SIGWINCH`, Windows VT console mode, streaming UTF-8/CSI/SS3/Kitty keyboard with `:event_type` release filtering/SGR mouse/bracketed paste decoder, pure-Go OSC 52 clipboard helpers, and panic/SIGINT idempotent restore) with **zero Charm dependencies** in root `go.mod`.
  - Optional isolated [`backend/uv`](backend/uv) Go sub-module wrapping `github.com/charmbracelet/ultraviolet` behind the exact same `term.Backend` interface.
- **Deterministic Harness Primitives (`pulse`)**:
  - **Priority Overlay Stack (`OverlayStack`)**: `PriorityPreempt` (e.g. approval dialogs) atomically clears lower overlays and blocks non-preempt pushes until resolved.
  - **Accidental-Input Protection (`InputGrace`)**: 425 ms quiet window / 1500 ms hard cap / 500 ms reopen skip absorbs burst keystrokes before an approval modal accepts input.
  - **5-Tier `FocusRouter` & `HitMap`**: Explicit deterministic keyboard precedence (`invariant keys` → `PriorityPreempt + InputGrace` → `global shortcuts` → `top overlay` → `focused pane`) plus Z-ordered mouse click-to-focus hit-testing (`HitMap`).
- **Unified 20 fps Clock & Fluent Easing (`clock`)**: Single epoch/sequence-validated timer with a strict **zero-idle-tick invariant** (`LiveClock: false` arms zero timers), 2 s lost-tick recovery, reduced-motion fallback (1 s cadence / static frames), pure-Go 0-alloc **Fluent cubic-bezier easing** (`FluentOut`, `FluentInOut`, `FluentSnap` + `Transition`), plus shimmer, scramble, and reveal-pacer effects.
- **Value-Equality Caching & Coalescing (`cache`)**: Generic `BlockCache[K, V]` separating width-epoch `Reset(width)` from theme/layout `Invalidate()` with independent group slots so collapsing a group never evicts child entries, plus a dirty-flag `Coalescer`.
- **Non-Global Resolved Themes (`theme`)**: Immutable `Theme` values with 28 semantic tokens, WCAG contrast-checked `BadgeInk`, JSON overrides that bump `ThemeEpoch`, instance-scoped `Registry`, and 3 built-in themes (`midnight`, `oled-mono`, and `dawn` with tuned light-surface Liquid Glass optics).
- **Responsive Layout & Widgets (`layout`, `widget`)**: Exact integer `SplitRow`/`SplitCol` constraint solver, compact/wide `EpochTracker` (`120×30` default breakpoint), and 18 composable widgets (`Text`, `Spinner`, `StatusBar`, `Toast`, `TextInput`, `TextArea`, `FilterList`, `Table`, `Tree`, `Markdown`, `Viewport`, `Modal`, `ApprovalModal`, `DiffView`, `Banner`, `ArtBox`, `ImageView`, `Sparkline`).
- **Headless Test Harness (`testkit`)**: Synchronous virtual-terminal `Harness` with controllable fake clock (`Advance`), key/paste/resize/theme injection, `PlainText()` golden snapshots, and zero-idle-tick assertions.

---

## Package Architecture

```
github.com/mevarx/Pulse (root go.mod: stdlib + x/sys + x/term ONLY)
├── pulse (root)     MVU Program, FrameContext, OverlayStack, InputGrace, FocusRouter, HitMap, KeyMap, Stream
├── term/            Backend interface, TTYBackend (Unix/Windows), MemoryBackend, InputDecoder (Kitty), OSC 52 Clipboard, Caps
├── gfx/             2D Cell Buffer, SubView, Unicode Width, Style/CIELAB Blend1D, Liquid Glass, Sub-Cell Canvases/Dither/Art, Diff, Compositor
├── clock/           20 fps Controller (no-idle-tick, Epoch/Seq), Fluent cubic-bezier easing, Shimmer/Scramble/Reveal
├── cache/           Generic BlockCache[K, V] (width vs theme epoch, group slots), Coalescer
├── layout/          Rect, Breakpoint/EpochTracker, exact integer SplitRow/SplitCol constraint solver
├── theme/           Immutable Theme & 28 semantic Tokens, WCAG BadgeInk, JSON overrides, Registry (midnight/oled-mono/dawn)
├── widget/          Text, Spinner, StatusBar, Toast, TextInput, TextArea, FilterList, Table, Tree, Markdown, Viewport, Modal, ApprovalModal, DiffView, Banner, ArtBox, ImageView, Sparkline
├── testkit/         Headless virtual-terminal Harness with fake clock & assertions
├── examples/demo/   Runnable Perrin-inspired agent harness demo + headless test suite
├── examples/artdemo/ Interactive TUI Art, Sub-Cell Canvas & Dithering gallery + headless tests
└── backend/uv/      [Optional isolated sub-module] Ultraviolet backend implementing term.Backend
```

All non-TTY packages (`gfx`, `clock`, `cache`, `layout`, `theme`, root `pulse`, `widget`, `testkit`) use **pure Go stdlib** with **zero external dependencies** and **zero package-level mutable globals** (every test runs with `t.Parallel()`).

---

## Benchmarks

Measured on Linux `amd64` (12th Gen Intel Core i5-12450HX):

### Core Rendering & Primitives

| Benchmark | Time / op | Bytes / op | Allocs / op |
| :--- | ---: | ---: | ---: |
| `gfx.BenchmarkDiffSingleCell` (120×40) | 33.8 µs | 0 B | 0 |
| `gfx.BenchmarkDiffFullFrame` (120×40) | 165.0 µs | 0 B | 0 |
| `gfx.BenchmarkCompositor` (120×40, 3 layers + dim) | 99.0 µs | 0 B | 0 |
| `gfx.BenchmarkApplyGlassRect` (Liquid Glass surface) | 434 µs | 0 B | 0 |
| `gfx.BenchmarkCompositorGlass` (glass + shadow + border + blit) | 527 µs | 0 B | 0 |
| `gfx.BenchmarkHalfBlockRender` (`HalfBlockCanvas`) | 30.5 µs | 0 B | 0 |
| `gfx.BenchmarkBrailleRender` (`BrailleCanvas`) | 26.4 µs | 0 B | 0 |
| `gfx.BenchmarkDitherBayer8` (`DitherGridInto`, Bayer 8×8) | 52.9 µs | 0 B | 0 |
| `gfx.BenchmarkDitherAtkinson` (`DitherGridInto`, Atkinson) | 65.1 µs | 0 B | 0 |
| `gfx.BenchmarkDitherFloydSteinberg` (`DitherGridInto`, Floyd-Steinberg) | 62.3 µs | 0 B | 0 |
| `gfx.BenchmarkDitherGradientRect` (ordered dithered gradient) | 34.1 µs | 0 B | 0 |
| `clock.BenchmarkTickDelay` | 2.4 ns | 0 B | 0 |
| `clock.BenchmarkCurveEval` (Fluent cubic-bezier) | 21.7 ns | 0 B | 0 |
| `clock.BenchmarkAdvanceReveal` | 175 ns | 0 B | 0 |
| `clock.BenchmarkShimmerRuns` | 444 ns | 128 B | 1 |
| `cache.BenchmarkBlockCacheLookupHit` | 0.12 ns | 0 B | 0 |
| `cache.BenchmarkCoalescer` | 0.29 ns | 0 B | 0 |

### Clean-Room `gfx.Diff` vs. Optional `backend/uv` (Ultraviolet, 80×24 TrueColor)

| Scenario (80×24 frame) | `gfx.Diff` (clean-room) | `ultraviolet.TerminalRenderer` (`backend/uv`) |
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

type counterModel struct{ count int }

func (m counterModel) Init() pulse.Cmd { return nil }

func (m counterModel) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Model, pulse.Cmd) {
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

func (m counterModel) View(ctx pulse.FrameContext) pulse.View {
	buf := gfx.NewBuffer(ctx.Width, ctx.Height)
	bg := ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgBase)
	buf.Clear(bg)
	buf.DrawBox(2, 1, 36, 5, gfx.BorderRounded, ctx.Style(ctx.Theme.Tokens.BorderFocused, ctx.Theme.Tokens.BgBase))
	buf.WriteString(4, 3, "Pulse Counter — press +/- or q", bg.Bold())
	return pulse.View{
		Root:      buf,
		AltScreen: true,
	}
}

func main() {
	p := pulse.NewProgram(counterModel{})
	if err := p.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

### Run the Interactive Demos

```bash
# Perrin-inspired agent harness demo
go run ./examples/demo

# TUI Art, Sub-Cell Canvas & Dithering gallery
go run ./examples/artdemo
```

In `examples/demo`, press `Ctrl+P` for the frosted Command Palette, `Ctrl+A` for the `PriorityPreempt` Approval Modal, `Ctrl+G` to cycle surface materials live (`glass` → `blurred` → `clear` → `solid`), `Ctrl+T` to cycle themes (`midnight` → `oled-mono` → `dawn`), `Ctrl+Y` to copy a session summary via OSC 52, `Ctrl+S` to simulate 20 fps token streaming, `Ctrl+B` / `Space` for sidebar and collapsible group toggles, and `Tab` or click any pane (`HitMap`) to focus the multiline `TextArea` composer or workspace `Tree`.

In `examples/artdemo`, press `a`/`Tab` to cycle procedural art (`plasma`, `sphere`, `contour`, `wave`, `dither-gradient`), `d` to cycle dithering kernels (`bayer8`, `atkinson`, `floyd-steinberg`, `bayer4`, `bayer2`, `ign`, `none`), `i` to toggle the floating Liquid Glass inspector, `g` to cycle surface materials, `m` to switch the `ImageView` preview (`half-block`/`braille`/`ascii`), `b` to switch `Sparkline` between Braille and block bars, `t` to cycle themes, and `Space` to pause (0 idle ticks).

### Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) and [AGENTS.md](AGENTS.md) for architecture invariants, commit conventions, and verification commands.

### Run Tests & Benchmarks

```bash
go test -race ./...
go test -bench=. -benchmem ./gfx/... ./clock/... ./cache/...
```

To test or benchmark the optional Ultraviolet backend sub-module:

```bash
cd backend/uv && go test -race -bench=. -benchmem ./...
```

## License

Pulse is licensed under the [MIT + NO CLAUDE License (MITNC-1.0)](https://github.com/the-shop/mitnc). See [LICENSE](LICENSE) for the full license text.
