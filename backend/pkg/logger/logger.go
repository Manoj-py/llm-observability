package slogger

import (
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
)

var once sync.Once
var logger *slog.Logger

func InitLogger(env string) *slog.Logger {
	once.Do(func() {
		var handler slog.Handler
		handler = slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
			Level:     slog.LevelInfo,
			AddSource: false,
		})

		logger = slog.New(handler)
	})
	return logger
}

func getCallerInfo() string {
	_, file, line, ok := runtime.Caller(2)
	if !ok {
		return "unknown:0"
	}
	return fmt.Sprintf("%s:%d", file, line)
}

func Info(msg string) {
	if logger != nil {
		logger.Info(msg)
	}
}

func Debug(msg string) {
	if logger != nil {
		logger.Debug(msg)
	}
}

func Error(msg string) {
	if logger != nil {
		logger.Error(fmt.Sprintf("%s | %s", msg, getCallerInfo()))
	}
}

func Warn(msg string) {
	if logger != nil {
		logger.Warn(msg)
	}
}
