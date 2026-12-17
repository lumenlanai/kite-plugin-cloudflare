package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/lumenlanai/kite-plugin-cloudflare/internal/cloudflare"
	"github.com/lumenlanai/kite/pluginsdk/devhost"
	"github.com/lumenlanai/kite/pluginsdk/server"
)

func main() {
	dev := flag.Bool("dev", false, "serve a streamable HTTP MCP endpoint on loopback")
	addr := flag.String("addr", "127.0.0.1:18792", "development endpoint address")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := serve(ctx, *dev, *addr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func serve(ctx context.Context, dev bool, addr string) error {
	plugin, err := newPlugin()
	if err != nil {
		return err
	}
	if dev {
		return devhost.Serve(ctx, addr, plugin)
	}
	return plugin.ServeStdio(ctx, os.Stdin, os.Stdout)
}

func newPlugin() (*server.Server, error) {
	return cloudflare.New(nil)
}
