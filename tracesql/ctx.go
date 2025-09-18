package tracesql

import (
	"context"
)

type ctxKeyType string

const ctxKey ctxKeyType = "tracesql"

func ContextWithQueryParams(ctx context.Context, args ...*QueryParam) (context.Context, []any) {
	if len(args) == 0 {
		return ctx, nil
	}
	traceOptions := make([]TraceConfig, len(args))
	mappedArgs := make([]any, len(args))
	for i, arg := range args {
		mappedArgs[i] = arg.Value
		traceOptions[i] = arg.cfg
	}
	return context.WithValue(ctx, ctxKey, traceOptions), mappedArgs
}

func GetTraceConfigsFromContext(ctx context.Context) []TraceConfig {
	val := ctx.Value(ctxKey)
	if val == nil {
		return nil
	}
	if options, ok := val.([]TraceConfig); ok {
		return options
	}
	return nil
}
