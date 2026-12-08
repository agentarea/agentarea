package sandboxcontract

import (
	"context"
	"fmt"
)

type startKey struct{}

// WithStart returns ctx carrying start, which a sandbox runtime calls once, right before it
// hands the command to the sandbox: placement, create, resume, hydration and the capacity
// wait before it leave the command unrun. A start that fails keeps the command unrun.
func WithStart(ctx context.Context, start func(context.Context) error) context.Context {
	return context.WithValue(ctx, startKey{}, start)
}

// Start calls ctx's start, if it carries one; its error is ErrNotStarted.
func Start(ctx context.Context) error {
	start, ok := ctx.Value(startKey{}).(func(context.Context) error)
	if !ok {
		return nil
	}
	if err := start(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrNotStarted, err)
	}
	return nil
}
