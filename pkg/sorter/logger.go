package sorter

// Logger that is able to send log messages from the sorter instance
type SorterLogger interface {
	// Log a message with a given format with the Debug log level
	Debugf(format string, args ...any)

	// Log a message with a given format with the Info log level
	Infof(format string, args ...any)

	// Log a message with a given format with the Warning log level
	Warnf(format string, args ...any)

	// Log a message with a given format with the Error log level
	Errorf(format string, args ...any)
}

type discardSorterLogger struct{}

func (dl *discardSorterLogger) Debugf(_ string, _ ...any) {}
func (dl *discardSorterLogger) Infof(_ string, _ ...any)  {}
func (dl *discardSorterLogger) Warnf(_ string, _ ...any)  {}
func (dl *discardSorterLogger) Errorf(_ string, _ ...any) {}

// Create a new sorter logger instance. The logs are not written anywhere. This logger can be used
// for mocking purposes or as a substitute for a provided nil reference logger
func getDiscardSorterLogger() SorterLogger {
	return new(discardSorterLogger)
}
