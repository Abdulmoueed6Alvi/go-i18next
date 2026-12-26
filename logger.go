package i18next

import (
	"log"
	"regexp"
	"strings"
)

// LogFunc gets i18next's log lines: level is "info", "warning" or "error".
type LogFunc func(level, message string)

// Logger writes i18next's log and warning lines when debug is on, to the
// "logger" option (a LogFunc) or to the standard log package.
type Logger struct {
	output LogFunc
	Debug  bool
	prefix string
	seen   map[string]bool
}

func newLogger(output LogFunc, debug bool) *Logger {
	return &Logger{output: output, Debug: debug, prefix: "i18next:", seen: map[string]bool{}}
}

func (l *Logger) create(name string) *Logger {
	return &Logger{output: l.output, Debug: l.Debug, prefix: l.prefix + ":" + name + ":", seen: map[string]bool{}}
}

func (l *Logger) logf(args ...any)  { l.forward("info", args, true) }
func (l *Logger) warn(args ...any)  { l.forward("warning", args, true) }
func (l *Logger) error(args ...any) { l.forward("error", args, false) }

func (l *Logger) once(key, level string, args ...any) {
	if !l.Debug || l.seen[key] || len(l.seen) >= 1000 {
		return
	}
	l.seen[key] = true
	if level == "warn" {
		l.warn(args...)
	} else {
		l.logf(args...)
	}
}

var controlChars = regexp.MustCompile(`[\x00-\x1f\x7f]`)

func (l *Logger) forward(level string, args []any, debugOnly bool) {
	if debugOnly && !l.Debug {
		return
	}
	parts := make([]string, len(args))
	for i, a := range args {
		if s, ok := a.(string); ok {
			parts[i] = controlChars.ReplaceAllString(s, " ")
		} else {
			parts[i] = toJSON(a)
		}
	}
	message := l.prefix + " " + strings.Join(parts, " ")
	if l.output != nil {
		l.output(level, message)
	} else {
		log.Print(message)
	}
}
