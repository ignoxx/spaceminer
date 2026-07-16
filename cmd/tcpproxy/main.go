package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/ignoxx/spaceminer/internal/netproxy"
)

func main() {
	listenAddress := flag.String("listen", "127.0.0.1:18082", "TCP listen address")
	target := flag.String("target", "", "TCP target host:port")
	flag.Parse()
	listener, err := net.Listen("tcp", *listenAddress)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := (netproxy.Proxy{Target: *target}).Serve(ctx, listener); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
