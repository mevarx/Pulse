# AGENTS.md — Pulse Contributor & AI Agent Guide

This guide documents the architecture, non-negotiable invariants, exact API contracts, build recipes, and verification gates for **Pulse** (`github.com/mevarx/Pulse`). Read this before editing code or building applications on Pulse.

---

## 1. Project Overview & Philosophy

**Pulse** is a clean-room Go TUI framework inspired by Bubble Tea v2 and distilled from production AI agent harnesses (**Perrin** and **Skinner**), combined with terminal Liquid Glass materiality.

Core principles:

- **Zero Charm dependencies in root module**: The root module (`github.com/mevarx/Pulse`, Go `1.24`) depends strictly on the Go standard library plus `golang.org/x/sys` and `golang.org/x/term`. Optional Charm Ultraviolet support lives in an isolated Go sub-module (`backend/uv/`).
- **Deterministic Elm/MVU runtime**: Every `Update` and `View` receives an immutable `pulse.FrameContext` snapshot (`Theme`, `Caps`, `Motion`, `Now`, `Width`, `Height`, `Compact`, `LayoutEpoch`, `ThemeEpoch`) — zero global mutable state.
- **2D Cell Buffer & 0-Alloc Diff Rendering**: All views render to flat `gfx.Buffer` cell grids, compose via `gfx.Compositor` (supporting Z-ordered layers, backdrop dimming, and Liquid Glass materiality), and emit minimal ANSI cursor/SGR transitions wrapped in DEC Mode 2026 synchronized output (`\x1b[?2026h`…`\x1b[?2026l`).
- **Safety & Determinism First**: High-stakes overlays use `PriorityPreempt` + `InputGrace` absorption; idle views arm zero animation ticks; headless tests run synchronously and deterministically via `testkit.Harness`.

---

## 2. Non-Negotiable Invariants

Any PR or agent edit **must** preserve all of the following invariants:

1. **Minimal Root Dependencies**: Root `go.mod` must ONLY require `golang.org/x/sys` and `golang.org/x/term` (zero `charmbracelet/*` or `charm.land/*` imports anywhere in the root module).
   - `gfx/`, `clock/`, `cache/`, `layout/`, and `theme/` must remain **100% pure Go standard library** (zero third-party imports).
2. **Zero Package-Level Mutable Globals**: Never introduce global active themes, global clocks, global caches, or global registries. State belongs to `Program`, `Model`, `Registry`, or component structs.
3. **Parallel-Safe Tests**: Every unit and integration test must call `t.Parallel()` and pass under `go test -race`.
4. **Cross-Platform Build Parity**: All packages (including `term/tty_unix.go` and `term/tty_windows.go`) must compile and vet cleanly for both Linux/Unix and `GOOS=windows GOARCH=amd64`.
5. **Zero-Alloc Hot Paths**: Keep `gfx.Diff`, `gfx.Compositor`, `gfx.ApplyGlassRect`, `gfx.HalfBlockCanvas.Render`, `gfx.BrailleCanvas.Render`, `gfx.DitherGridInto`, `gfx.DitherGradientRect`, `gfx.DrawDitherWave` (ordered `HalfBlock`), `clock.TickDelay`, `clock.Curve.Eval`, `cache.BlockCache.Lookup`, and `cache.Coalescer` allocation-free (`0 B/op`, `0 allocs/op`) on steady-state frames.
6. **No Idle Ticks**: When `pulse.View.LiveClock == false`, `Program` and `testkit.Harness` must arm **0** ticks and cancel any armed tick timer.
7. **Scratch Files Excluded**: `tmp.md` is git-ignored; never commit scratch notes or temporary generator scripts.

---

## 3. Architecture & Package Map

### Dependency Graph

```text
                    ┌──────────────────────────────────────────┐
                    │              examples/demo               │
                    └───────┬────────────────────┬─────────────┘
                            ▼                    ▼
                     ┌─────────────┐      ┌─────────────┐
                     │   widget/   │      │  testkit/   │
                     └──────┬──────┘      └──────┬──────┘
                            └─────────┬──────────┘
                                      ▼
                            ┌───────────────────┐
                            │   pulse (root)    │
                            └──┬──┬──┬──┬──┬──┬─┘
           ┌───────────────────┘  │  │  │  │  └──────────────────┐
           ▼          ▼           ▼  │  ▼  ▼                     ▼
      ┌─────────┐ ┌───────┐ ┌───────┐│┌────────┐ ┌────────┐ ┌────────┐
      │  term/  │ │ gfx/  │ │clock/ │││layout/ │ │ theme/ │ │ cache/ │
      └────▲────┘ └───────┘ └───────┘│└────────┘ └────────┘ └────────┘
           │  (x/sys, x/term)        │ (all 5 above: 100% Go stdlib)
           │                         └───────────────────────────┘
      ┌────┴──────────────────────┐
      │ backend/uv/ (sub-module)  │  (isolated go.mod; optional Ultraviolet)
      └───────────────────────────┘
```

### Package Inventory

| Package | Path | Deps | Responsibility |
|---|---|---|---|
| `pulse` | `./*.go` | internal + stdlib | MVU `Model`/`Component`/`View`, `Program`, `FrameContext`, `Msg`/`Cmd` (`Batch`/`Sequence`/`Quit`), `OverlayStack`, `InputGrace`, `FocusRouter`, `HitMap`, `KeyMap`, `Stream`/`CoalescedStream`. |
| `term` | `./term/` | `x/sys`, `x/term` | `Backend` interface, `TTYBackend` (Unix raw+`SIGWINCH` / Windows VT console), `MemoryBackend`, streaming `InputDecoder` (UTF-8, CSI/SS3, Kitty keyboard `:event_type`/functional keys, SGR mouse, bracketed paste), OSC 52 clipboard (`ClipboardWriteSeq`/`WriteClipboard`), `Caps` (`NO_COLOR` > `CLICOLOR_FORCE`), `MotionPolicy` (`off` > `reduced` > `auto`). |
| `gfx` | `./gfx/` | stdlib only | Unicode display width (`RuneWidth`/`StringWidth`), `Color`/`Style`/CIELAB `LerpLAB`/`Blend1D`, 2D `Buffer` + clipped `SubView` with wide-rune overlap repair, minimal ANSI `Diff` (Mode 2026 sync output), Z-sorted `Compositor`, Liquid Glass materiality (`gfx/glass.go`), sub-cell canvases (`HalfBlockCanvas`, `SextantCanvas`, `BrailleCanvas`, `QuadCanvas`, `PixelGrid`), 13 ordered & error-diffusion dithering kernels (`gfx/dither.go`), interactive Perlin FBM domain-warped wave (`gfx/wave.go`), `4×8` shape-matching ASCII & animated GIF decoding (`gfx/ascii_shape.go`, `gfx/ascii_anim.go`), and procedural TUI art + styled `Banner` (`gfx/art.go`, `gfx/ascii.go`). |
| `clock` | `./clock/` | stdlib only | 20 FPS `Controller` (epoch/seq validation, no-idle-tick, 2s lost-tick recovery), pure clock math (`TickIndex`/`Frame`/`TickDelay`), visual effects (`ShimmerRuns`, `ScrambleRow`, `Ellipsis`, `AdvanceReveal`), Fluent cubic-bezier `Curve` & `Transition`. |
| `cache` | `./cache/` | stdlib only | Generic value-keyed `BlockCache[K comparable, V any]` with independent `Groups` map, `Reset(width)` vs `Invalidate()`, and `Coalescer` dirty-flag batching. |
| `layout` | `./layout/` | stdlib only | Integer `Rect` (`Empty`/`Inset`/`Contains`/`Center`/`Place` with 9-way `Anchor`), responsive `Breakpoint` (`DefaultBreakpoint = {120, 30}`) + `EpochTracker`, exact integer water-filling `SplitRow`/`SplitCol` and 2D `Grid` (`Spec`: `Fixed`/`Flex`/`Min`/`Max`). |
| `theme` | `./theme/` | stdlib only | Immutable `Theme` value (28 semantic `Tokens` + `Overrides`/`SyntaxColors`), `Color{R, G, B uint8, Set bool}` (distinguishes `#000000` from unset), WCAG `ContrastRatio`/`BadgeInk`, `ParseJSONOverride`, thread-safe non-global `Registry`, 3 built-in themes (`midnight` obsidian black default, `oled-mono`, `dawn`). |
| `widget` | `./widget/` | internal + stdlib | 26 composable components: `Text`, `Spinner`/`StatusBar`, `Toast`, `TextInput`, `TextArea`, `FilterList`, `Table`, `Tree`, `Markdown`, `Viewport[K]`, `Modal`/`ApprovalModal`, `DiffView`, `Banner`, `ArtBox`, `ImageView`, `ASCIIPlayer`, `Sparkline`, plus everyday UI kit `ProgressBar` (`widget/progress.go`), `HelpBar` (`widget/help.go`), `Paginator` (`widget/paginator.go`), `Stopwatch`/`Timer` (`widget/clock.go`), `FilePicker` (`widget/filepicker.go`), `Tabs` (`widget/tabs.go`), and fuzzy `CommandPalette` (`widget/palette.go`, `widget/fuzzy.go`). |
| `testkit` | `./testkit/` | internal + stdlib | Headless `Harness` with virtual `gfx.Buffer`, fake clock `Advance(d)`, `Send`/`SendKey`/`PressKey`/`Type`/`Paste`/`Resize`/`SetTheme`, `DrainCmds`, ANSI diff capture, `AssertContains`/`AssertNotContains`. |
| `main` | `./examples/demo/` | internal + stdlib | Runnable Perrin-inspired showcase (`go run ./examples/demo`) demonstrating responsive layout, cached transcript + collapsible group, syntax-highlighted `Markdown`, two-band `DiffView`, workspace `Tree`, multiline `TextArea` composer, `HitMap` click-to-focus, streaming, `Ctrl+P` palette, `Ctrl+A` approval preemption, `Ctrl+T` theme cycling, `Ctrl+G` material cycling, and `Ctrl+Y` OSC 52 copy. |
| `main` | `./examples/widgets/` | internal + stdlib | Runnable everyday UI kit workbench (`go run ./examples/widgets`) showcasing `ProgressBar`, `FilePicker`, `Stopwatch`, `Timer`, `Paginator`, `HelpBar` (`?` Liquid Glass cheat-sheet), animated `Tabs`, and the `CommandPalette` (`Ctrl+P`) with zero idle ticks once animations settle. |
| `main` | `./examples/sysmon/` | internal + stdlib | Live `btop`-style telemetry dashboard (`go run ./examples/sysmon`) with 12 CIELAB core meters, Braille sparklines, sortable process `Table`, and floating Liquid Glass inspector. |
| `main` | `./examples/packager/` | internal + stdlib | Concurrent 5× build pipeline (`go run ./examples/packager`) with KPI cards, CIELAB progress bars, Braille throughput chart, event log, and 0-tick completion. |
| `main` | `./examples/doomfire/` | internal + stdlib | PS1 DOOM Fire (`go run ./examples/doomfire`) in `2W×3H` sextant, `2W×4H` dual-color Braille HD, or `4×8` shape-matching ASCII with frosted Liquid Glass HUD. |
| `main` | `./examples/artdemo/` | internal + stdlib | Runnable TUI Art & Dither gallery (`go run ./examples/artdemo`) demonstrating `Banner`, `ArtBox` (11 procedural scenes including `ArtDitherWave` with mouse trails/ripples × 13 dithering kernels), `ASCIIPlayer`, floating Liquid Glass `ImageView` inspector, `Sparkline`, theme cycling, and zero-idle-tick pause (`Space`). |
| `uv` | `./backend/uv/` | separate `go.mod` | Optional `github.com/charmbracelet/ultraviolet` adapter (`UVBackend` implementing `term.Backend`) isolated via `replace github.com/mevarx/Pulse => ../..`. |

---

## 4. Key Design Contracts

### `pulse.OverlayStack` Priority Preemption (`overlay.go`)
- Priorities: `PriorityNormal` < `PriorityModal` < `PriorityPreempt`.
- `Overlay` interface: `ID() string`, `Priority() Priority`, `Update(msg Msg, ctx FrameContext) (Cmd, bool)`, `Render(ctx FrameContext, buf *gfx.Buffer)`.
- Methods: `Push(Overlay) bool`, `Pop()`, `PopID(id)`, `Has(id)`, `HasPriority(p)`, `Top()`, `Empty()`, `Len()`, `All()`.
- **Security invariant**: Pushing a `PriorityPreempt` overlay immediately clears all existing overlays with priority `< PriorityPreempt`. While any `PriorityPreempt` overlay is on the stack, `Push` rejects any non-preempt overlay (`returns false`).

### `pulse.InputGrace` (`grace.go`)
- Prevents accidental confirmation of a just-opened high-stakes prompt by in-flight keystrokes.
- Defaults: `DefaultQuietWindow = 425 * time.Millisecond`, `DefaultMaxCap = 1500 * time.Millisecond`, `DefaultReopenSkip = 500 * time.Millisecond`.
- Methods: `Open(id string, now time.Time)`, `Close(now time.Time)`, `Absorb(now time.Time) bool`, `Active(now time.Time) bool`.
- Contract: While active, `Absorb(now)` drops keys and restarts `QuietWindow` from `now`, capped strictly at `openedAt + MaxCap`. Reopening the exact same non-empty `id` within `ReopenSkip` after `Close` skips grace. `InputGrace` **never approves** any action.

### `pulse.FocusRouter` 5-Tier Precedence (`focus.go`)
`FocusRouter.Route(msg KeyMsg, ctx FrameContext) (Cmd, bool)` dispatches keys strictly in this order:
1. **Invariant keys** (`RegisterInvariant`, e.g. `"ctrl+c"`): routed to an active `PriorityPreempt` overlay first (**bypassing `InputGrace`**), otherwise to the invariant handler.
2. **`PriorityPreempt` overlay**: checked against optional `SetPreemptGrace` (`InputGrace`); captures all non-invariant keys so nothing leaks underneath.
3. **Always-global shortcuts** (`RegisterGlobal`, fallback `SetGlobalHandler`).
4. **Top overlay** on `OverlayStack`: overlays with `Priority() >= PriorityModal` trap unhandled keys.
5. **Focused pane** (`RegisterPane`, `UnregisterPane`, `Focus`, `SetFocus`, `Cycle`, `Panes`).

### `pulse.HitMap` Z-Ordered Mouse Hit-Testing (`hit.go`)
- Zero-global, reusable per-frame hit registry: `HitRegion{ID string, Rect layout.Rect, Z int}`, `NewHitMap()`, `Reset()`, `Register(id, rect, z)`, `HitTest(x, y) (string, bool)`, `Regions()`.
- Precedence: highest `Z` wins; ties at equal `Z` break in favor of the last registered region (topmost painter wins).

### `term` OSC 52 Clipboard & Kitty Keyboard Protocol (`term/clipboard.go`, `term/input.go`)
- `ClipboardWriteSeq(text)` emits base64-encoded `\x1b]52;c;<b64>\x07`; `ClipboardClearSeq()` emits `\x1b]52;c;\x07`; `WriteClipboard(w, caps, text)` is a no-op when `caps.Dumb` is true.
- `InputDecoder` parses Kitty keyboard CSI colon subparameters (`CSI codepoint[:shifted][:base];modifiers[:event_type] u`), cleanly ignoring key release events (`:3`), mapping Kitty PUA functional keys (`57344..57454`), and handling `CSI 1;mod P/Q/R/S` F1–F4.

### `clock.Controller` & Fluent Easing (`clock/clock.go`, `clock/effects.go`, `clock/easing.go`)
- Constants: `DefaultFPS = 20`, `DefaultInterval = 50 * time.Millisecond`, `StaticRefresh = time.Second`, `LostTickAfter = 2 * time.Second`, `TickSlack = time.Microsecond`.
- `Controller` (zero value ready):
  - `Arm(now, live, animated) (delay, Tick, ok)`: returns `ok=false` when `!live` (no-idle-tick invariant) or when an armed tick is younger than `LostTickAfter`; past `LostTickAfter` it supersedes `Seq` for lost-tick recovery; uses `DefaultInterval` when `animated`, else `StaticRefresh`.
  - `Accept(t Tick) bool`: rejects stale `Epoch`, stale `Seq`, or duplicate deliveries; clears `Armed` and updates `LastTickAt`.
  - `BumpEpoch()`: invalidates all in-flight ticks from earlier states/turns.
- Pure math & motion: `NormalizeInterval`, `TickIndex`, `Frame`, `TickDelay`, `ShimmerTier`/`ShimmerRuns`, `ScrambleBirthStep`/`ScrambleRow` (10 pre-rendered const frames, `.` birth glyph, static frame-0 fallback), `Ellipsis` (width-3 padded when `hasSuffix`), `RevealStep` (`max(3, (backlog+7)/8)`), `AdvanceReveal`, `RevealPrefix`.
- Fluent cubic-bezier easing (`clock/easing.go`): `Curve` (`CubicBezier(x1, y1, x2, y2)`, 0-alloc `Eval(t)` clamped `[0, 1]`), Fluent presets `FluentOut = (0.16, 1.0, 0.3, 1.0)`, `FluentInOut = (0.4, 0.0, 0.2, 1.0)`, `FluentSnap = (0.22, 1.0, 0.36, 1.0)`, and `Transition` (`Start`, `Value`, `Done` — snaps immediately to `1.0` / `true` when `!animated`).

### `cache.BlockCache` & `cache.Coalescer` (`cache/block.go`, `cache/coalescer.go`)
- `BlockCache[K comparable, V any]` (zero value ready):
  - Per-index child slots (`Lookup`, `Store`, `EnsureSlot`) plus an **independent** `Groups map[int]Entry[K, V]` (`LookupGroup`, `StoreGroup`) so collapsing a group never evicts expanded child entries.
  - **Width vs. Epoch invalidation**: `Reset(width)` is a no-op if `width == c.Width()` and clears entries + updates `Width()` when width changes. `Invalidate()` unconditionally clears slots and groups **without** modifying `Width()` (use on `ThemeEpoch` / `LayoutEpoch` changes).
  - `Trim(n)` discards slots and groups `>= n`; `Renders()` exposes cumulative store count as a test seam.
- `Coalescer`: `MarkDirty()`, `Dirty()`, `Flush(fn)` (runs `fn` only if dirty, clears dirty before calling `fn`), `FlushNow(fn)` (immediate discrete flush, clears dirty), `Flushes()`.

### `gfx` Buffer, Diff, Compositor & Liquid Glass (`gfx/`)
- **Wide-rune safety** (`gfx/buffer.go`): `Cell{Rune, Width, Style}` uses `Width == 0` for the trailing continuation cell of a width-2 CJK/emoji rune. Overwriting either half automatically clears its orphan partner half. `SubView` (`buf.Sub(x, y, w, h)`) strictly clips all draws and wide runes.
- **Minimal Diff** (`gfx/diff.go`): `Diff(prev, curr, dst, DiffOpts{SyncOutput, TrueColor, NoColor})` skips unchanged cells and continuation cells, elides redundant CUP/SGR codes, emits 0 bytes on no-op frames, and wraps non-empty updates in `\x1b[?2026h`…`\x1b[?2026l` when `SyncOutput` is true.
- **Liquid Glass Materiality** (`gfx/glass.go`, `gfx/compositor.go`):
  - 4 materials (`gfx.Material`): `MaterialSolid`, `MaterialClear`, `MaterialBlurred`, `MaterialGlass` (`DefaultGlassOpts(mat, tint, accent, dark)` — tuned separately for dark themes `Midnight`/`OLEDMono` and light theme `Dawn` with airy frost tint, softer `0.22` shadow, and crisp hairline + bright TL specular glint).
  - `ApplyShadow`: soft 2-col right + 1-row bottom multiplicative darkening preserving underlying runes.
  - `ApplyGlassRect`: luminance-adaptive CIELAB tinting, vibrancy lift (`1.30`), top-to-bottom vertical sheen, deterministic triangular monochrome frost grain, and softened backdrop glyphs.
  - `DrawGlassBorder`: directional corner-light optical border physics (`L = normalize(-0.55, -0.83)` dot outward normal + TL/BR > TR/BL diagonal corner-light + `AccentColor` bezel prism).
  - **`Layer.Glass` & `blitOverGlass` transparency rule**: When `Layer.Glass != nil`, `Compositor.Compose` runs `ApplyShadow` → `ApplyGlassRect` → `DrawGlassBorder` → `blitOverGlass`. Cells matching `cell.Rune == 0 || (cell.Rune == ' ' && cell.Style.IsZero())` are **transparent** (letting frosted backdrop and border shine through). Styled cells with `Bg.Kind == ColorNone` (including spaces inside multi-word styled strings) overwrite underlying runes cleanly and inherit the frosted glass `Bg` per cell.

### `gfx` Sub-Cell Canvases, Dithering, Perlin FBM Wave & TUI Art (`gfx/`)
- **Sub-Cell Canvases** (`gfx/canvas.go`): `HalfBlockCanvas` (`W×2H` pixels via `'▀'` top=Fg/bottom=Bg), `SextantCanvas` (`2W×3H` solid Unicode 13 block sextants), `BrailleCanvas` (`2W×4H` dots via `0x2800 | bits` with Bresenham lines, circles, polylines, and dual-color packing), `QuadCanvas` (`2W×2H` quadrants via 16 Unicode block runes), and `PixelGrid` (`FromImage` area downsampling + bilinear upsampling).
- **13 Dithering Kernels & Image Rasterizers** (`gfx/dither.go`): `DitherNone`, `DitherBayer2`, `DitherBayer4`, `DitherBayer8`, `DitherBlueNoise` (`16×16` void-and-cluster), `DitherHalftone` (45° dot screen), `DitherLines` (scanline screen), `DitherCrosshatch` (diagonal diamond hatch), `DitherIGN`, serpentine `DitherFloydSteinberg`, `DitherAtkinson`, `DitherJarvis`, and `DitherStucki`; linear-light & sRGB modes; shade ramps (`RampBlocks`, `RampASCII`, `RampASCIIDetailed`, `RampBraille`, `RampDots`); 0-alloc `OrderedThreshold`, `OrderedThresholdAnimated`, and `DitherGridInto`; `DitherGradientRect`/`Animated`; and `RenderImageHalfBlock`/`Sextant`/`Braille`/`BrailleDual`/`Quad`/`ASCII`.
- **Perlin FBM Dither Wave** (`gfx/wave.go`): Pure-stdlib Gustavson 2D `PerlinNoise2D`, ridged `abs()` FBM, domain warping (+ optional `DoubleWarp`), shadow toe-crush curve, linear→sRGB quantization, interactive `DitherWaveState` (`WaveErase`/`WaveReveal`/`WaveRipple` pointer trails, Gaussian click ripples, radial smoothstep intro reveal, `Busy()`), clean `packBrailleOnBg` output (zero cell seams), and `0 B/op` ordered `HalfBlock` fast path.
- **Everyday UI Kit Widgets** (`widget/progress.go`, `widget/help.go`, `widget/paginator.go`, `widget/clock.go`, `widget/filepicker.go`, `widget/tabs.go`, `widget/palette.go`, `widget/fuzzy.go`): Zero-global, pure-stdlib components — `ProgressBar` (8-level `▏▎▍▌▋▊▉█` sub-cell track, CIELAB gradient, `clock.Transition` Fluent easing, indeterminate shimmer, `NeedsTick()`), `HelpBar` (keycap pills from `*pulse.KeyMap`, truncation `…`, floating `MaterialGlass` cheat-sheet `Layer`), `Paginator` (`dots`/`arabic`/`bar`), `Stopwatch` & `Timer` (deterministic `ctx.Now`, urgency shift, single-shot `OnTimeout`, `NeedsTick()`), and `FilePicker` (pure stdlib, `/` live filter, `.` hidden toggle, parent history, `FormatByteSize`).
- **Tabs, Fuzzy Matching & Command Palette** (`widget/tabs.go`, `widget/fuzzy.go`, `widget/palette.go`):
  - `Tabs`: `TabItem{Label, Badge, Disabled}`, `NewTabs`/`Add`/`SetItems`, `Select`/`Next`/`Prev`/`ActiveTab`, `OnChange`, keys `left/right/h/l`, `tab/shift+tab`, `home/end`, `1-9`. Active tab renders as a Primary pill with an accent underline that slides via `clock.Transition` (`FluentOut`, `Duration`); overflow windows around the active tab with `‹`/`›` indicators and `NeedsTick()` arms zero idle ticks once settled.
  - `FuzzyMatch(query, target) (score, positions, ok)`: case-insensitive subsequence matcher with DP alignment favoring word boundaries, camelCase humps, and consecutive runs; returns matched rune indices for highlighting.
  - `CommandPalette`: `PaletteCommand{ID, Title, Description, Category, KeyHint, Keywords, Disabled, Run}`; live `TextInput` query, score-sorted fuzzy results, disabled-command skipping, `OnRun` fallback, `OnClose` dismiss, key-hint pills, `Render` for inline use, and a Liquid Glass `Layer` for `OverlayStack` composition (transparent body via `theme.Color{}` mapping when translucent).
- **Procedural Art & Widgets** (`gfx/art.go`, `gfx/ascii.go`, `gfx/ascii_shape.go`, `gfx/ascii_anim.go`, `widget/art.go`, `widget/ascii_player.go`, `widget/sparkline.go`): Styled banners (`RenderBanner`/`RenderStyledBanner`), `DrawPlasmaMode`, `DrawTorus`, `DrawFlowField`, `DrawDitherCompare`, `DrawContour`, `DrawWave`, `DrawShadedSphereMode`, `DrawMetaballsShapeASCII`, `DrawSilhouetteSceneShapeASCII`, plus `widget.Banner`, `widget.ArtBox` (`ArtDitherWave` etc.), cached `widget.ImageView`, `widget.ASCIIPlayer`, and `widget.Sparkline`.

### `theme.Theme` & `theme.Registry` (`theme/theme.go`, `theme/builtin.go`)
- `theme.Color{R, G, B uint8, Set bool}` implements `image/color.Color` and distinguishes pure black (`#000000`, `Set: true`) from unset zero values (`Set: false`). Convert to `gfx.Color` via `FrameContext.Color(c)` (which also honors `Caps.NoColor`).
- `Tokens` defines 28 semantic roles validated by `Theme.MissingTokens()`. `Overrides` + `SyntaxColors` hold derived/overridable component tokens resolved by `Theme.Resolve()`.
- `BadgeInk(darkInk, lightInk, fill)` picks the higher WCAG 2.1 `ContrastRatio`.
- `ParseJSONOverride(base, data)` overlays partial JSON definitions onto `base` and bumps `Epoch` by 1.
- 3 complete built-in themes (zero missing tokens, verified WCAG contrast) registered in `NewRegistry()`: `Midnight()` (`"midnight"`, true-black `#050505` obsidian surfaces with coral `#ff7b54` / gold `#fbbf24` / orchid `#c084fc` / emerald `#4ade80` accents), `OLEDMono()` (`"oled-mono"`, pure `#000000` monochrome), and `Dawn()` (`"dawn"`, `Light: true` warm paper).

---

## 5. How to Build with Pulse

### Minimal `pulse.Model` & `Program`

```go
package main

import (
	"context"
	"log"

	pulse "github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/gfx"
	"github.com/mevarx/Pulse/term"
	"github.com/mevarx/Pulse/theme"
)

type App struct{ count int }

func (a *App) Init() pulse.Cmd { return nil }

func (a *App) Update(msg pulse.Msg, ctx pulse.FrameContext) (pulse.Model, pulse.Cmd) {
	if km, ok := msg.(pulse.KeyMsg); ok {
		switch km.String() {
		case "ctrl+c", "q":
			return a, pulse.Quit()
		case "space", "enter":
			a.count++
		}
	}
	return a, nil
}

func (a *App) View(ctx pulse.FrameContext) pulse.View {
	buf := gfx.NewBuffer(ctx.Width, ctx.Height)
	st := ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgBase)
	buf.Clear(st)
	buf.WriteString(2, 1, "Pulse App — press Space to increment, q to quit", st.Bold())
	return pulse.View{
		Root:           buf,
		AltScreen:      true,
		MouseMode:      term.MouseClick,
		BracketedPaste: true,
		Background:     ctx.Theme.Tokens.BgBase,
		LiveClock:      false, // Zero ticks when idle!
	}
}

func main() {
	prog := pulse.NewProgram(&App{}, pulse.WithTheme(theme.Midnight()))
	if err := prog.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

### Adding a Cached `widget.Viewport` Component

```go
type blockKey struct {
	ID      int
	Version int
}

vp := widget.NewViewport[blockKey]()
vp.SetItems([]widget.ViewportItem[blockKey]{
	{
		Key:     blockKey{ID: 1, Version: 1},
		GroupID: "tools",
		Render: func(ctx pulse.FrameContext, width int) *gfx.Buffer {
			b := gfx.NewBuffer(width, 1)
			b.WriteString(0, 0, "Read gfx/glass.go", ctx.Style(ctx.Theme.Tokens.FgBase, ctx.Theme.Tokens.BgBase))
			return b
		},
	},
})
// Forward mouse wheel & scroll keys in Update:
vp.Update(msg, ctx)
// Render into a sub-buffer; automatically calls Reset(width) and Invalidate() on ThemeEpoch/LayoutEpoch bumps:
vp.Render(ctx, contentBuf)
// Collapse/expand without evicting child slots:
vp.ToggleGroup("tools")
```

### Adding a `PriorityPreempt` Overlay with `InputGrace`

```go
// Construct at open time (arms InputGrace 425ms quiet / 1500ms cap; defaults to MaterialGlass & Deny):
modal := widget.NewApprovalModal("approve-cmd", "Confirm Action", "Run `rm -rf build/`?", ctx.Now)
modal.OnDecision = func(d widget.ApprovalDecision) pulse.Cmd {
	overlays.PopID("approve-cmd")
	return nil
}
// Pushing PriorityPreempt drops any open PriorityNormal/PriorityModal overlays and blocks new ones:
overlays.Push(modal)

// In View(ctx), emit modal.Layer(...) into pulse.View.Layers (with DimBackdrop + Glass):
layers := []gfx.Layer{modal.Layer(ctx, ctx.Width, ctx.Height, 100)}
```

### Live Theme & Surface Material Switching

```go
// Switch theme without globals — return a Cmd emitting ThemeChangedMsg (or call prog.SetTheme(next)):
reg := theme.NewRegistry() // midnight, oled-mono, dawn
nextTheme, _ := reg.Get("oled-mono")
cmd := func() pulse.Msg { return pulse.ThemeChangedMsg{Theme: nextTheme} }

// Switch Liquid Glass material on any widget.Modal or widget.ApprovalModal:
m := widget.NewModal("Command Palette", 60, 16)
m.Material = gfx.MaterialGlass // or MaterialBlurred, MaterialClear, MaterialSolid
layer := m.Layer(ctx, ctx.Width, ctx.Height, 50, func(ctx pulse.FrameContext, inner gfx.SubView) {
	// Use transparent Bg (theme.Color{}) so frosted glass shines behind text!
	inner.WriteString(1, 0, "Select action", ctx.Style(ctx.Theme.Tokens.FgBase, theme.Color{}))
})
```

### Headless Testing with `testkit.Harness`

```go
func TestAppFlow(t *testing.T) {
	t.Parallel()

	h := testkit.New(&App{}, 120, 32, testkit.WithTheme(theme.Midnight()))
	h.AssertContains(t, "Pulse App")

	// Verify idle zero-tick invariant:
	h.Advance(5 * time.Second)
	if h.TicksDelivered() != 0 {
		t.Fatalf("expected 0 idle ticks, got %d", h.TicksDelivered())
	}

	// Verify responsive resize across 120x30 breakpoint and live theme switching:
	h.Resize(100, 26) // bumps LayoutEpoch, Compact=true
	h.SetTheme(theme.Dawn()) // bumps ThemeEpoch
	h.SendKey(term.KeyEvent{Key: term.KeyRune, Rune: 'q'})
	if !h.Quit() {
		t.Fatal("expected QuitMsg")
	}
}
```

### Opting Into the Isolated Ultraviolet Backend (`backend/uv`)

In your own application's `go.mod`, add `github.com/mevarx/Pulse/backend/uv` and pass `uv.New()` via `pulse.WithBackend`:

```go
import (
	pulse "github.com/mevarx/Pulse"
	uv "github.com/mevarx/Pulse/backend/uv"
)

prog := pulse.NewProgram(model, pulse.WithBackend(uv.New()))
```

---

## 6. Verification Commands

Run these from the repository root before considering any change complete:

```bash
# 1. Full race-detector test suite across all 16 root packages
go test -race -count=1 ./...

# 2. Static analysis
go vet ./...

# 3. Windows VT cross-compilation check
GOOS=windows GOARCH=amd64 go build ./...
GOOS=windows GOARCH=amd64 go vet ./...

# 4. Input decoder fuzzing
go test -fuzz=FuzzDecodeInput -fuzztime=3s ./term/...

# 5. Performance & zero-alloc benchmarks
go test -bench=. -benchmem -run='^$' ./gfx/... ./clock/... ./cache/...

# 6. Verify pure-stdlib isolation of core packages (no external imports)
go list -f '{{.ImportPath}}: {{.Imports}}' ./gfx ./clock ./cache ./layout ./theme

# 7. Isolated Ultraviolet sub-module verification
(cd backend/uv && go test -race -count=1 ./... && go vet ./... && GOOS=windows GOARCH=amd64 go build ./...)
```
