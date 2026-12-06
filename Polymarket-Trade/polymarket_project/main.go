package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"Polymarket/internal/storage"
	"Polymarket/internal/tui"

	tea "charm.land/bubbletea/v2"
)

func main() {
	analyze := flag.Bool("analyze", false, "print quantitative summary of data/opportunities.jsonl and data/trades.jsonl")
	flag.Parse()

	store := storage.NewStore("data")
	if *analyze {
		rep, err := store.AnalyzeTelemetry()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("Polymarket Telemetry Summary (%s/)\n", store.Dir())
		fmt.Printf("  Opportunity samples : %d\n", rep.OppSamples)
		fmt.Printf("  Executable Taker+   : %d\n", rep.PositiveOpps)
		fmt.Printf("  Fee-Erased (Maker?) : %d\n", rep.FeeErasedOpps)
		fmt.Printf("  Maker-Taker 0%% opps : %d\n", rep.MakerOpps)
		if rep.OppSamples > 0 {
			fmt.Printf("  Best Net Edge (bps) : %.1f (%s)\n", rep.BestNetEdgeBps, rep.BestEvent)
		}
		fmt.Printf("  Trade records       : %d\n", rep.TradeRecords)
		return
	}

	if err := run(store); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(store *storage.Store) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	model := tui.NewModel(ctx, store)
	defer model.Close()

	_, err := tea.NewProgram(model, tea.WithContext(ctx)).Run()
	return err
}
