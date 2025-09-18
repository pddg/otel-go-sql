package tracesql

import (
	"fmt"
)

type TraceQueryParamMode int

const (
	MASK TraceQueryParamMode = iota
	TRACE
)

type TraceConfig struct {
	mode TraceQueryParamMode

	maxLength int
	formatter func(any) string
}

type QueryParam struct {
	cfg   TraceConfig
	Value any
}

func DefaultQueryParamFormatter(v any) string {
	if stringer, ok := v.(fmt.Stringer); ok {
		return stringer.String()
	}
	return fmt.Sprintf("%v", v)
}

func NewQueryParam(option TraceQueryParamMode, value any, opts ...TraceOption) *QueryParam {
	param := &QueryParam{
		cfg: TraceConfig{
			mode:      option,
			maxLength: 256,
			formatter: DefaultQueryParamFormatter,
		},
		Value: value,
	}
	for _, apply := range opts {
		apply(&param.cfg)
	}
	return param
}

func TraceParam(value any, opts ...TraceOption) *QueryParam {
	return NewQueryParam(TRACE, value, opts...)
}

func MaskParam(value any, opts ...TraceOption) *QueryParam {
	return NewQueryParam(MASK, value, opts...)
}
