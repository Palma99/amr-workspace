package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"amr-workspace/internal/cli"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := cli.Run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "amr-workspace:", err)
		os.Exit(1)
	}
}
