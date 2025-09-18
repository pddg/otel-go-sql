package tracesql

import (
	"context"
	"database/sql/driver"
	"strconv"

	"github.com/XSAM/otelsql"
	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.37.0"
)

func TraceAttributes(ctx context.Context, method otelsql.Method, query string, args []driver.NamedValue) []attribute.KeyValue {
	if len(args) == 0 {
		return nil
	}
	traceConfigs := GetTraceConfigsFromContext(ctx)
	if traceConfigs == nil {
		// デフォルトはすべてignore
		return nil
	}
	if len(traceConfigs) != len(args) {
		// 引数と対応するconfigの数が異なる場合はすべてignore
		return nil
	}
	attrs := make([]attribute.KeyValue, len(args))
	for i, arg := range args {
		cfg := traceConfigs[i]
		attrs[i] = toAttribute(arg, cfg)
	}
	return attrs
}

func toAttribute(arg driver.NamedValue, cfg TraceConfig) attribute.KeyValue {
	argName := arg.Name
	if argName == "" {
		argName = strconv.Itoa(arg.Ordinal)
	}
	switch cfg.mode {
	case MASK:
		return semconv.DBQueryParameter(argName, "****")
	case TRACE:
		valStr := cfg.formatter(arg.Value)
		if cfg.maxLength > 0 && len(valStr) > cfg.maxLength {
			valStr = valStr[:cfg.maxLength] + "... (more than " + strconv.Itoa(cfg.maxLength) + " chars)"
		}
		return semconv.DBQueryParameter(argName, valStr)
	default:
		return semconv.DBQueryParameter(argName, "****")
	}
}
