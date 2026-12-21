package pulse

import (
	"context"
	"time"
)

// Stream returns a Cmd that reads the next value from ch and emits a StreamMsg[T].
// If ctx is canceled, StreamMsg[T]{Err: ctx.Err(), Closed: true} is emitted.
// If ch closes, StreamMsg[T]{Closed: true} is emitted.
//
// Models typically re-issue Stream(ctx, ch) after handling each non-closed StreamMsg[T].
func Stream[T any](ctx context.Context, ch <-chan T) Cmd {
	if ch == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return func() Msg {
		select {
		case <-ctx.Done():
			return StreamMsg[T]{Err: ctx.Err(), Closed: true}
		case v, ok := <-ch:
			if !ok {
				return StreamMsg[T]{Closed: true}
			}
			return StreamMsg[T]{Value: v}
		}
	}
}

// CoalescedStream batches bursty items from a channel into slices delivered as
// StreamMsg[[]T] so high-frequency producers (such as streaming tokens or logs)
// do not trigger a render per item.
type CoalescedStream[T any] struct {
	ch       <-chan T
	window   time.Duration
	maxBatch int
}

// NewCoalescedStream wraps ch to coalesce items arriving within window up to
// maxBatch items per batch. If maxBatch <= 0, a default batch cap of 64 is used.
func NewCoalescedStream[T any](ch <-chan T, window time.Duration, maxBatch int) *CoalescedStream[T] {
	if maxBatch <= 0 {
		maxBatch = 64
	}
	if window < 0 {
		window = 0
	}
	return &CoalescedStream[T]{
		ch:       ch,
		window:   window,
		maxBatch: maxBatch,
	}
}

// Next returns a Cmd that waits for at least one item from the stream, drains
// any burst items arriving within the configured coalesce window (up to
// maxBatch), and emits StreamMsg[[]T].
//
// If the channel closes after delivering items in the current batch, both Value
// and Closed=true are populated so no buffered items are lost.
func (s *CoalescedStream[T]) Next(ctx context.Context) Cmd {
	if s == nil || s.ch == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return func() Msg {
		// Wait for the first item, close, or cancellation.
		var first T
		select {
		case <-ctx.Done():
			return StreamMsg[[]T]{Err: ctx.Err(), Closed: true}
		case v, ok := <-s.ch:
			if !ok {
				return StreamMsg[[]T]{Closed: true}
			}
			first = v
		}

		batch := make([]T, 1, min(s.maxBatch, 16))
		batch[0] = first

		// Non-blocking drain of any already-buffered items.
		for len(batch) < s.maxBatch {
			select {
			case v, ok := <-s.ch:
				if !ok {
					return StreamMsg[[]T]{Value: batch, Closed: true}
				}
				batch = append(batch, v)
			default:
				goto maybeWaitWindow
			}
		}
		return StreamMsg[[]T]{Value: batch}

	maybeWaitWindow:
		if s.window <= 0 {
			return StreamMsg[[]T]{Value: batch}
		}

		timer := time.NewTimer(s.window)
		defer func() {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}()

		for len(batch) < s.maxBatch {
			select {
			case <-ctx.Done():
				return StreamMsg[[]T]{Value: batch, Err: ctx.Err(), Closed: true}
			case <-timer.C:
				return StreamMsg[[]T]{Value: batch}
			case v, ok := <-s.ch:
				if !ok {
					return StreamMsg[[]T]{Value: batch, Closed: true}
				}
				batch = append(batch, v)
			}
		}
		return StreamMsg[[]T]{Value: batch}
	}
}

// StreamBatch is a convenience wrapper around NewCoalescedStream(ch, window, maxBatch).Next(ctx).
func StreamBatch[T any](ctx context.Context, ch <-chan T, window time.Duration, maxBatch int) Cmd {
	return NewCoalescedStream(ch, window, maxBatch).Next(ctx)
}
