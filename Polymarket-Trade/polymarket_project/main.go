package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"Polymarket/internal/storage"
	"Polymarket/internal/tui"

	tea "charm.land/bubbletea/v2"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	store := storage.NewStore("data")
	model := tui.NewModel(ctx, store)
	defer model.Close()

	_, err := tea.NewProgram(model, tea.WithContext(ctx)).Run()
	return err
}
