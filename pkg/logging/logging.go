// Package logging provides level-filtered logging on top of the standard
// library log package. It preserves the standard log output format while
// honoring the configured LOG_LEVEL threshold.
package logging

import (
	"log"
	"strings"
	"sync/atomic"
)

// Level is a logging severity threshold. Higher values are more severe.
type Level int32

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

var currentLevel atomic.Int32

func init() {
	currentLevel.Store(int32(LevelInfo))
}

// ParseLevel converts a LOG_LEVEL string to a Level. Parsing is
// case-insensitive and trims surrounding whitespace. "warning" is accepted
// as an alias for "warn". Empty or unknown values default to info.
func ParseLevel(level string) Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return LevelDebug
	case "warn", "warning":
		return LevelWarn
	case "error":
		return LevelError
	default:
		return LevelInfo
	}
}

// Configure sets the global logging threshold from a LOG_LEVEL string.
func Configure(level string) {
	currentLevel.Store(int32(ParseLevel(level)))
}

// CurrentLevel returns the active logging threshold.
func CurrentLevel() Level {
	return Level(currentLevel.Load())
}

func enabled(level Level) bool {
	return level >= CurrentLevel()
}

func output(format string, args ...any) {
	if len(args) == 0 {
		log.Print(format)
		return
	}
	log.Printf(format, args...)
}

func logf(level Level, format string, args ...any) {
	if !enabled(level) {
		return
	}
	output(format, args...)
}

// Debugf logs at debug level; emitted only when the threshold is debug.
func Debugf(format string, args ...any) {
	logf(LevelDebug, format, args...)
}

// Infof logs at info level; emitted when the threshold is debug or info.
func Infof(format string, args ...any) {
	logf(LevelInfo, format, args...)
}

// Warnf logs at warning level; emitted unless the threshold is error.
func Warnf(format string, args ...any) {
	logf(LevelWarn, format, args...)
}

// Errorf logs at error level; emitted at every threshold.
func Errorf(format string, args ...any) {
	logf(LevelError, format, args...)
}

// fatal is overridable in tests to avoid os.Exit.
var fatal = log.Fatalf

// Fatalf logs at fatal level and exits. Fatal messages are always emitted
// regardless of the configured threshold.
func Fatalf(format string, args ...any) {
	if len(args) == 0 {
		fatal("%s", format)
		return
	}
	fatal(format, args...)
}
