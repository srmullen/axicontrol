//go:build unix

// Command axisim is an axicli-compatible simulated AxiDraw: point
// AXICONTROL_AXICLI_BIN at it to run axicontrol without hardware. All
// behaviour lives in internal/axisim.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/srmullen/axicontrol/internal/axisim"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := axisim.Run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
