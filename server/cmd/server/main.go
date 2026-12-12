package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/labstack/echo/v5"
	"github.com/yannick2009/yily/internal/adapter"
	"github.com/yannick2009/yily/internal/config"
	"github.com/yannick2009/yily/internal/router"
)

// entry point for the server application.
func main() {
	// Load configuration settings. Refuse to start with a clear, stack-free
	// error when the required environment is missing or invalid.
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// Initialize the database connection
	db := adapter.NewDB()

	// Create a new router instance with the database and configuration
	server := router.New(db, cfg)

	// Setup graceful shutdown on SIGINT or SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sc := echo.StartConfig{
		Address: ":52015",
	}

	if err := sc.Start(ctx, server); err != nil && !errors.Is(err, http.ErrServerClosed) {
		server.Logger.Error("failed to start server", "error", err)
	}
}
