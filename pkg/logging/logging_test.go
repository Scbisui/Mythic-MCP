package logging

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func setupLogCapture(t *testing.T) *bytes.Buffer {
	t.Helper()

	oldWriter := log.Writer()
	oldFlags := log.Flags()
	oldPrefix := log.Prefix()
	oldLevel := currentLevel.Load()

	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetFlags(0)
	log.SetPrefix("")

	t.Cleanup(func() {
		log.SetOutput(oldWriter)
		log.SetFlags(oldFlags)
		log.SetPrefix(oldPrefix)
		currentLevel.Store(oldLevel)
	})

	return &buf
}

func emitAllLevels() {
	Debugf("debug-msg")
	Infof("info-msg")
	Warnf("warn-msg")
	Errorf("error-msg")
}

func TestConfigureAndFiltering(t *testing.T) {
	tests := []struct {
		name   string
		level  string
		expect []string
		absent []string
	}{
		{
			name:   "debug shows all",
			level:  "debug",
			expect: []string{"debug-msg", "info-msg", "warn-msg", "error-msg"},
		},
		{
			name:   "info shows info warn error",
			level:  "info",
			expect: []string{"info-msg", "warn-msg", "error-msg"},
			absent: []string{"debug-msg"},
		},
		{
			name:   "warn shows warn error",
			level:  "warn",
			expect: []string{"warn-msg", "error-msg"},
			absent: []string{"debug-msg", "info-msg"},
		},
		{
			name:   "warning alias",
			level:  "  WARNING ",
			expect: []string{"warn-msg", "error-msg"},
			absent: []string{"debug-msg", "info-msg"},
		},
		{
			name:   "error shows error only",
			level:  "ERROR",
			expect: []string{"error-msg"},
			absent: []string{"debug-msg", "info-msg", "warn-msg"},
		},
		{
			name:   "empty defaults to info",
			level:  "",
			expect: []string{"info-msg", "warn-msg", "error-msg"},
			absent: []string{"debug-msg"},
		},
		{
			name:   "unknown defaults to info",
			level:  "verbose",
			expect: []string{"info-msg", "warn-msg", "error-msg"},
			absent: []string{"debug-msg"},
		},
		{
			name:   "mixed case debug",
			level:  "  DeBuG  ",
			expect: []string{"debug-msg", "info-msg", "warn-msg", "error-msg"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := setupLogCapture(t)
			Configure(tt.level)
			emitAllLevels()

			out := buf.String()
			for _, want := range tt.expect {
				assert.Contains(t, out, want)
			}
			for _, unwanted := range tt.absent {
				assert.NotContains(t, out, unwanted)
			}
		})
	}
}

func TestParseLevel(t *testing.T) {
	assert.Equal(t, LevelDebug, ParseLevel("debug"))
	assert.Equal(t, LevelInfo, ParseLevel("info"))
	assert.Equal(t, LevelWarn, ParseLevel("warn"))
	assert.Equal(t, LevelWarn, ParseLevel("warning"))
	assert.Equal(t, LevelError, ParseLevel("error"))
	assert.Equal(t, LevelInfo, ParseLevel(""))
	assert.Equal(t, LevelInfo, ParseLevel("nonsense"))
}

func TestDefaultLevelIsInfo(t *testing.T) {
	assert.Equal(t, LevelInfo, ParseLevel(""))
	Configure("")
	assert.Equal(t, LevelInfo, CurrentLevel())
}

func TestFatalfAlwaysEmitted(t *testing.T) {
	buf := setupLogCapture(t)

	oldFatal := fatal
	fatal = func(format string, args ...any) {
		if len(args) == 0 {
			log.Print(format)
			return
		}
		log.Printf(format, args...)
	}
	t.Cleanup(func() { fatal = oldFatal })

	Configure("error")
	Fatalf("fatal-msg %d", 7)
	assert.Contains(t, buf.String(), "fatal-msg 7")

	buf.Reset()
	Fatalf("fatal-plain")
	assert.Contains(t, buf.String(), "fatal-plain")
}

func TestFatalfBypassesThreshold(t *testing.T) {
	buf := setupLogCapture(t)

	oldFatal := fatal
	fatal = func(format string, args ...any) {
		log.Printf(format, args...)
	}
	t.Cleanup(func() { fatal = oldFatal })

	// Even at the most restrictive threshold, fatal is still emitted.
	Configure("error")
	Debugf("suppressed-debug")
	Infof("suppressed-info")
	Warnf("suppressed-warn")
	Fatalf("always-fatal")

	out := buf.String()
	assert.True(t, strings.Contains(out, "always-fatal"))
	assert.NotContains(t, out, "suppressed-debug")
	assert.NotContains(t, out, "suppressed-info")
	assert.NotContains(t, out, "suppressed-warn")
}

func TestConfigureDoesNotPolluteAfterCleanup(t *testing.T) {
	// Verify cleanup restores the previous global level.
	before := CurrentLevel()
	t.Run("changes level", func(t *testing.T) {
		setupLogCapture(t)
		Configure("debug")
		assert.Equal(t, LevelDebug, CurrentLevel())
	})
	assert.Equal(t, before, CurrentLevel())
}
