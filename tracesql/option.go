package tracesql

type TraceOption func(*TraceConfig)

func WithMaxLength(length int) TraceOption {
	return func(c *TraceConfig) {
		c.maxLength = length
	}
}

func WithFormatter(formatter func(any) string) TraceOption {
	return func(c *TraceConfig) {
		c.formatter = formatter
	}
}
