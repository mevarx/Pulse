package widget

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/mevarx/Pulse"
	"github.com/mevarx/Pulse/clock"
	"github.com/mevarx/Pulse/gfx"
)

func TestASCIIPlayerCachingPlaybackAndNoColor(t *testing.T) {
	t.Parallel()

	t0 := time.Unix(1700000000, 0)
	makeImg := func(x0 int) *image.NRGBA {
		im := image.NewNRGBA(image.Rect(0, 0, 40, 20))
		for y := 4; y < 16; y++ {
			for x := x0; x < x0+12 && x < 40; x++ {
				im.SetNRGBA(x, y, color.NRGBA{R: 255, G: 220, B: 180, A: 255})
			}
		}
		return im
	}

	p := NewASCIIPlayer()
	p.SetAnimation(&gfx.ASCIIAnimation{
		Frames: []gfx.ASCIIFrame{
			{Image: makeImg(2), Duration: 100 * time.Millisecond},
			{Image: makeImg(22), Duration: 100 * time.Millisecond},
		},
		Width:  40,
		Height: 20,
		Total:  200 * time.Millisecond,
	})
	if !p.IsAnimated() || p.FrameCount() != 2 {
		t.Fatalf("unexpected animation metadata: anim=%v count=%d", p.IsAnimated(), p.FrameCount())
	}

	buf := gfx.NewBuffer(24, 8)
	ctx := testCtx(t0, true)

	// First render computes once; repeated identical frames hit cache.
	p.Render(ctx, buf)
	p.Render(ctx, buf)
	if p.Renders() != 1 {
		t.Fatalf("expected cache hit on settled frame: Renders()=%d", p.Renders())
	}

	// Advance clock by 120ms -> advances to frame 1 and invalidates cache.
	p.Update(pulse.TickMsg{Tick: clock.Tick{At: t0, Seq: 1}}, testCtx(t0, true))
	p.Update(pulse.TickMsg{Tick: clock.Tick{At: t0.Add(120 * time.Millisecond), Seq: 2}}, testCtx(t0.Add(120*time.Millisecond), true))
	if p.FrameIndex() != 1 {
		t.Fatalf("expected frame 1 after 120ms, got %d", p.FrameIndex())
	}
	p.Render(ctx, buf)
	if p.Renders() != 2 {
		t.Fatalf("expected re-render on frame advance: Renders()=%d", p.Renders())
	}

	// Pause stops frame progression.
	p.Paused = true
	p.Update(pulse.TickMsg{Tick: clock.Tick{At: t0.Add(240 * time.Millisecond), Seq: 3}}, testCtx(t0.Add(240*time.Millisecond), true))
	if p.FrameIndex() != 1 {
		t.Fatalf("paused player should hold frame 1, got %d", p.FrameIndex())
	}

	// NoColor leaves zero Fg/Bg colors set.
	ncCtx := ctx
	ncCtx.Caps.NoColor = true
	p.Render(ncCtx, buf)
	for _, c := range buf.Cells {
		if c.Style.Fg.IsSet() || c.Style.Bg.IsSet() {
			t.Fatalf("NoColor ASCIIPlayer leaked color: %+v", c.Style)
		}
	}
}
