package turnstatus

import "context"

type ProgressFunc func(toolNames []string)

type key struct{}

func WithProgress(ctx context.Context, fn ProgressFunc) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, key{}, fn)
}

func Report(ctx context.Context, toolNames []string) {
	if fn, ok := ctx.Value(key{}).(ProgressFunc); ok && fn != nil {
		fn(toolNames)
	}
}
