# Pulse Examples

A curated suite of runnable TUI applications built natively on **Pulse** — zero Charm dependencies in the root module, zero package-level mutable globals, deterministic `FrameContext` rendering, and strict zero-idle-tick pausing (`LiveClock: false`).

Several examples draw inspiration from [`charmbracelet/bubbletea/examples`](https://github.com/charmbracelet/bubbletea/tree/main/examples) (such as `doom-fire`, `realtime`, `table`, `package-manager`, `progress-animated`, `spinner`, and `canvas`), re-engineered to showcase Pulse's `2W×3H` sextants, `2W×4H` dual-color Braille HD, `4×8` shape-matching ASCII, CIELAB perceptual gradients, Liquid Glass materiality, and zero-allocation diff rendering.

---

## Gallery Index

| Example | Run Command | Bubble Tea Inspiration | Highlights |
| :--- | :--- | :--- | :--- |
| [`demo`](demo/) | `go run ./examples/demo` | `chat`, `composable-views`, `glamour`, `textarea`, `tabs` | Perrin-inspired AI harness: Command Palette (`MaterialGlass`), `PriorityPreempt` `ApprovalModal` + `InputGrace`, `Markdown`, `DiffView`, `Tree`, `HitMap`, OSC 52 copy, 20 fps streaming. |
| [`sysmon`](sysmon/) | `go run ./examples/sysmon` | `realtime`, `table`, `table-resize`, `timer`, `stopwatch` | Live `btop`-style telemetry: 12 CIELAB heat-colored core meters, dual-row Braille `Sparkline` charts, sortable process `Table`, and floating `MaterialGlass` inspector modal. |
| [`packager`](packager/) | `go run ./examples/packager` | `package-manager`, `progress-animated`, `progress-download`, `spinner` | 5× concurrent build & install pipeline: 4 KPI cards, CIELAB gradient progress bars, stage summary strip, Braille throughput chart, scrolling event log, and 0-tick completion. |
| [`doomfire`](doomfire/) | `go run ./examples/doomfire` | `doom-fire`, `canvas`, `cellbuffer`, `eyes` | PS1 DOOM Fire in `2W×3H` Unicode 13 sextants, `2W×4H` dual-color Braille HD, or `4×8` shape-ASCII, 3 CIELAB heat palettes, live wind/heat control, and frosted Liquid Glass HUD. |
| [`widgets`](widgets/) | `go run ./examples/widgets` | `progress`, `filepicker`, `stopwatch`, `timer`, `paginator`, `help` | Everyday UI kit: 8-level sub-cell progress bars, pure-stdlib filtered file picker, deterministic clocks, paginator, and Liquid Glass help sheet (with individual GIFs). |
| [`artdemo`](artdemo/) | `go run ./examples/artdemo` | `canvas`, `image`, `spinner`, `splash` | TUI Art & Dither Studio: Perlin FBM dither wave (13 kernels + mouse ripples), `4×8` shape-matching ASCII scenes, animated GIF player (`widget.ASCIIPlayer`), 3D Z-buffered torus, and 8-kernel animated linear-light dither comparison. |

---

## Detailed Screenshots

### [`demo`](demo/) — Agent Harness & Liquid Glass

![Pulse interactive demo showcase](../assets/demo-showcase.gif)

| Midnight (`MaterialGlass` Command Palette) | OLEDMono (`PriorityPreempt` Approval Modal) | Dawn (Light-Theme Liquid Glass) |
| :---: | :---: | :---: |
| ![Midnight glass](../assets/demo-midnight-glass.png) | ![OLEDMono approval](../assets/demo-oled-approval.png) | ![Dawn light](../assets/demo-dawn-light.png) |

**Keys**: `Ctrl+P` palette · `Ctrl+A` approval modal · `Ctrl+G` cycle glass material · `Ctrl+T` cycle theme · `Ctrl+S` stream tokens · `Ctrl+Y` OSC 52 copy · `Tab` / click panes (`HitMap`).

---

### [`sysmon`](sysmon/) — Live System & Process Monitor

![Pulse sysmon](../assets/demo-sysmon.png)

**Keys**: `↑`/`↓` select process · `Enter` floating Liquid Glass inspector · `s` sort (`CPU` → `MEM` → `PID`) · `g` cycle glass material · `Space` pause (`0` ticks) · `t` cycle theme · `q` quit.

---

### [`packager`](packager/) — Concurrent Package & Build Pipeline

![Pulse packager](../assets/demo-packager.png)

**Keys**: `Space` pause/resume (`0` ticks) · `r` replay pipeline · `t` cycle theme · `q` quit. Automatically stops ticking when all 12 targets finish.

---

### [`doomfire`](doomfire/) — PS1 DOOM Fire (`2×3` Sextant / `2×4` Braille HD / `4×8` ASCII)

![Pulse doomfire](../assets/demo-doomfire.png)

**Keys**: `v` cycle mode (`Sextant` → `Braille HD` → `Shape ASCII`) · `p` cycle palette (`inferno` → `plasma` → `emerald`) · `←`/`→` wind · `↑`/`↓` heat · `i` toggle HUD · `g` cycle glass material · `Space` pause (`0` ticks) · `t` cycle theme · `q` quit.

---

### [`widgets`](widgets/) — Everyday UI Kit

See **[`widgets/README.md`](widgets/README.md)** for full details on each component.

| `ProgressBar` | `FilePicker` |
| :---: | :---: |
| ![ProgressBar](../assets/widget-progress.gif) | ![FilePicker](../assets/widget-filepicker.gif) |

| `Stopwatch` & `Timer` | `Paginator` |
| :---: | :---: |
| ![Stopwatch and Timer](../assets/widget-clocks.gif) | ![Paginator](../assets/widget-paginator.gif) |

| `HelpBar` (Compact Keycaps + Liquid Glass Cheat-Sheet) | `Tabs` (Animated Indicator + Badges) |
| :---: | :---: |
| ![HelpBar](../assets/widget-help.gif) | ![Tabs](../assets/widget-tabs.gif) |

| `CommandPalette` (Fuzzy Search + Key Hints + Liquid Glass) |
| :---: |
| ![CommandPalette](../assets/widget-palette.gif) |

**Keys**: `1–4`/`Tab` switch tabs · `Ctrl+P` fuzzy command palette · `+/-` step progress · `/` filter files · `.` toggle hidden · `s`/`l` stopwatch run/lap · `d`/`r` timer run/reset · `h`/`l`/`p` paginate & style · `?` Glass help sheet · `t` theme · `q` quit.

---

### [`artdemo`](artdemo/) — Sub-Cell Art, Perlin FBM Dither Wave, `4×8` Shape ASCII & Animated Dithering

| Perlin FBM Wave (`bayer8`, `oled-mono`) | Perlin FBM Wave (`blue-noise`, `midnight` + ripple) |
| :---: | :---: |
| ![Dither Wave Bayer 8x8](../assets/demo-dither-wave.png) | ![Dither Wave Blue Noise](../assets/demo-dither-wave-blue-noise.png) |

| Backlit Night Landscape (`4×8` Shape ASCII) | Animated Metaballs (`4×8` Shape ASCII) |
| :---: | :---: |
| ![Silhouette](../assets/demo-shape-ascii-silhouette.png) | ![Metaballs](../assets/demo-shape-ascii-metaballs.png) |

![4x8 Shape-ASCII Torus](../assets/demo-torus-ascii.png)

**Keys**: `a`/`Tab` cycle scene · `v` cycle render mode · `d` cycle 13 dither kernels · `l` toggle linear-light dithering · `f` cycle banner font · `m` cycle `ImageView` mode · `i` toggle glass inspector · `g` cycle glass material · `b` toggle Braille/block sparkline · `t` cycle theme · `Space` pause (`0` ticks) · move/click mouse on `dither-wave` for interactive trail & ripple pulses.

---

## Running Tests

Every example ships with parallel `testkit.Harness` tests verifying interactions and the zero-idle-tick invariant:

```bash
go test -race ./examples/...
```
