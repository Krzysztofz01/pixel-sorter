package log

import "github.com/Krzysztofz01/pixel-sorter/pkg/sorter"

type Logger interface {
	Debugf(format string, args ...any)
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
}

var _ Logger = (*internalLogger)(nil)

func CreateLogger(verbose bool) (Logger, error) {
	return createLogger("pixel-sorter-cli", verbose)
}

var _ sorter.SorterLogger = (*internalLogger)(nil)

func CreateSorterLogger(verbose bool) (sorter.SorterLogger, error) {
	return createLogger("pixel-sorter", verbose)
}
