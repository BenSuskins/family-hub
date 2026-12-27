package dashboard

import (
	"context"
	"fmt"
	"time"
)

// start returns a single-use await function. Each read gets its own deadline
// at launch. A late producer can always exit even if the caller has left.
// Adapters must honour cancellation to stop underlying I/O.
func start[T any](
	parent context.Context,
	timeout time.Duration,
	read func(context.Context) (T, error),
) func() (T, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		var outcome result
		defer func() {
			if p := recover(); p != nil {
				outcome.err = fmt.Errorf("dashboard read panicked: %v", p)
			}
			if ctx.Err() != nil {
				outcome.err = ctx.Err()
			}
			done <- outcome
		}()
		if ctx.Err() == nil {
			outcome.value, outcome.err = read(ctx)
		}
	}()
	return func() (T, error) {
		defer cancel()
		select {
		case r := <-done:
			return r.value, r.err
		case <-ctx.Done():
			// A sibling may have taken the whole budget while this read finished.
			select {
			case r := <-done:
				return r.value, r.err
			default:
				var zero T
				return zero, ctx.Err()
			}
		}
	}
}
