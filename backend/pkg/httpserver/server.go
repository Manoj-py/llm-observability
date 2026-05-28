package httpserver

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	slogger "github.com/Manoj-py/llm-observability/backend/pkg/logger"
)

// Serve runs an HTTP handler with graceful shutdown on SIGINT/SIGTERM. It is
// shared by all binaries so the shutdown semantics are identical everywhere.
func Serve(handler http.Handler, port, name string) error {
	server := &http.Server{
		Addr:    fmt.Sprintf(":%s", port),
		Handler: handler,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	go func() {
		slogger.Info(fmt.Sprintf("[%s] listening on port %s", name, port))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slogger.Error(fmt.Sprintf("[%s] failed to start: %s", name, err.Error()))
		}
	}()

	<-quit
	slogger.Info(fmt.Sprintf("[%s] shutdown signal received, draining...", name))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		slogger.Error(fmt.Sprintf("[%s] graceful shutdown failed: %s", name, err.Error()))
		return err
	}

	slogger.Info(fmt.Sprintf("[%s] shutdown complete", name))
	return nil
}
