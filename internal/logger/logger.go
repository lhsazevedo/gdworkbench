package logger

import (
	"fmt"
	"io"
	"os"
)

// Logger handles both user-facing output and developer-facing logs
// These are independently controllable:
// - Output: user-oriented progress information (verbose flag)
// - Logs: developer-oriented debug information (log level)
type Logger struct {
	verbose   bool
	logLevel  LogLevel
	output    io.Writer
	logOutput io.Writer
}

// LogLevel defines the level for developer-facing logs
type LogLevel int

const (
	// LogLevelOff disables all developer logs
	LogLevelOff LogLevel = iota
	// LogLevelError shows only error logs
	LogLevelError
	// LogLevelWarn shows warnings and errors
	LogLevelWarn
	// LogLevelInfo shows info, warnings, and errors
	LogLevelInfo
	// LogLevelDebug shows all logs including debug information
	LogLevelDebug
	// LogLevelTrace shows all logs including trace information
	LogLevelTrace
)

// Package-level logger instance
var defaultLogger *Logger = New(false, LogLevelOff)

// Set configures the package-level logger
func Set(l *Logger) {
	defaultLogger = l
}

// Get returns the current package-level logger (useful for testing)
func Get() *Logger {
	return defaultLogger
}

// New creates a new logger with the specified settings
func New(verbose bool, logLevel LogLevel) *Logger {
	return &Logger{
		verbose:   verbose,
		logLevel:  logLevel,
		output:    os.Stdout,
		logOutput: os.Stderr,
	}
}

// Output methods - User-facing progress information

// Progress outputs user progress information (only when verbose is enabled)
func (l *Logger) Progress(format string, args ...interface{}) {
	if l.verbose {
		fmt.Fprintf(l.output, format+"\n", args...)
	}
}

// Info outputs basic informational messages (always shown to user unless silent)
func (l *Logger) Info(format string, args ...interface{}) {
	fmt.Fprintf(l.output, format+"\n", args...)
}

// Warning outputs warning messages to the user (always shown unless silent)
func (l *Logger) Warning(format string, args ...interface{}) {
	fmt.Fprintf(l.output, "Warning: "+format+"\n", args...)
}

// Log methods - Developer-facing logs

// LogTrace logs trace messages for developers
func (l *Logger) LogTrace(format string, args ...interface{}) {
	if l.logLevel >= LogLevelTrace {
		fmt.Fprintf(l.logOutput, "[TRACE] "+format+"\n", args...)
	}
}

// LogDebug logs debug messages for developers
func (l *Logger) LogDebug(format string, args ...interface{}) {
	if l.logLevel >= LogLevelDebug {
		fmt.Fprintf(l.logOutput, "[DEBUG] "+format+"\n", args...)
	}
}

// LogInfo logs informational messages for developers
func (l *Logger) LogInfo(format string, args ...interface{}) {
	if l.logLevel >= LogLevelInfo {
		fmt.Fprintf(l.logOutput, "[INFO] "+format+"\n", args...)
	}
}

// LogWarn logs warning messages for developers
func (l *Logger) LogWarn(format string, args ...interface{}) {
	if l.logLevel >= LogLevelWarn {
		fmt.Fprintf(l.logOutput, "[WARN] "+format+"\n", args...)
	}
}

// LogError logs error messages for developers
func (l *Logger) LogError(format string, args ...interface{}) {
	if l.logLevel >= LogLevelError {
		fmt.Fprintf(l.logOutput, "[ERROR] "+format+"\n", args...)
	}
}

// IsVerbose returns true if verbose output is enabled
func (l *Logger) IsVerbose() bool {
	return l.verbose
}

// Package-level convenience functions that use the default logger

// Progress outputs user progress information using the default logger
func Progress(format string, args ...interface{}) {
	defaultLogger.Progress(format, args...)
}

// Info outputs basic informational messages using the default logger
func Info(format string, args ...interface{}) {
	defaultLogger.Info(format, args...)
}

// Warning outputs warning messages using the default logger
func Warning(format string, args ...interface{}) {
	defaultLogger.Warning(format, args...)
}

// LogTrace logs trace messages using the default logger
func LogTrace(format string, args ...interface{}) {
	defaultLogger.LogTrace(format, args...)
}

// LogDebug logs debug messages using the default logger
func LogDebug(format string, args ...interface{}) {
	defaultLogger.LogDebug(format, args...)
}

// LogInfo logs informational messages using the default logger
func LogInfo(format string, args ...interface{}) {
	defaultLogger.LogInfo(format, args...)
}

// LogWarn logs warning messages using the default logger
func LogWarn(format string, args ...interface{}) {
	defaultLogger.LogWarn(format, args...)
}

// LogError logs error messages using the default logger
func LogError(format string, args ...interface{}) {
	defaultLogger.LogError(format, args...)
}

// IsVerbose returns true if verbose output is enabled on the default logger
func IsVerbose() bool {
	return defaultLogger.IsVerbose()
}
