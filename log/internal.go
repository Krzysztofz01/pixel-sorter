package log

import (
	"fmt"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type internalLogger struct {
	Logger *zap.SugaredLogger
	Prefix string
}

func (i *internalLogger) Debugf(format string, args ...any) {
	i.Logger.Debugln(i.Prefixed(format, args...))
}

func (i *internalLogger) Infof(format string, args ...any) {
	i.Logger.Infoln(i.Prefixed(format, args...))
}

func (i *internalLogger) Warnf(format string, args ...any) {
	i.Logger.Warnln(i.Prefixed(format, args...))
}

func (i *internalLogger) Errorf(format string, args ...any) {
	i.Logger.Errorln(i.Prefixed(format, args...))
}

func (i *internalLogger) Fatalf(format string, args ...any) {
	i.Logger.Fatalln(i.Prefixed(format, args...))
}

func (i *internalLogger) Prefixed(format string, args ...any) string {
	if len(args) > 0 {
		format = fmt.Sprintf(format, args...)
	}

	return fmt.Sprintf("[%s] %s", i.Prefix, format)
}

func createLogger(prefix string, verbose bool) (*internalLogger, error) {
	if len(prefix) == 0 {
		return nil, fmt.Errorf("log: prefix cannot be an empty")
	}

	config := zap.NewProductionConfig()

	config.Encoding = "console"
	config.OutputPaths = []string{"stdout"}
	config.ErrorOutputPaths = []string{"stderr"}
	config.EncoderConfig.TimeKey = ""
	config.EncoderConfig.CallerKey = ""
	config.EncoderConfig.ConsoleSeparator = " "
	config.EncoderConfig.EncodeLevel = func(l zapcore.Level, enc zapcore.PrimitiveArrayEncoder) {
		enc.AppendString("[" + l.CapitalString() + "]")
	}

	if verbose {
		config.Level = zap.NewAtomicLevelAt(zap.DebugLevel)
		config.DisableStacktrace = false
	} else {
		config.Level = zap.NewAtomicLevelAt(zap.InfoLevel)
		config.DisableStacktrace = true
	}

	logger, err := config.Build()
	if err != nil {
		return nil, fmt.Errorf("log: failed to build the logger: %w", err)
	}

	return &internalLogger{
		Logger: logger.Sugar(),
		Prefix: prefix,
	}, nil
}
