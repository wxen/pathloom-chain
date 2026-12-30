// Command pathloom manages a self-hosted Pathloom site or hub.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/wxen/pathloom-chain/internal/chain"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "pathloom:", e)
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) < 2 {
		return errors.New("usage: pathloom <validate|check-copy|init|serve|reset-admin|renew-local|fetch> [flags]")
	}
	op := os.Args[1]
	f := flag.NewFlagSet(op, flag.ExitOnError)
	config := f.String("config", "config.json", "path to a JSON deployment configuration")
	state := f.String("state", "", "absolute path to the private state directory")
	bundle := f.String("bundle", "", "new absolute directory for credential handover, outside state")
	site := f.String("site", "", "site ID (fetch)")
	port := f.Int("port", 0, "port number (fetch)")
	name := f.String("domain", "", "registered service name (fetch)")
	if e := f.Parse(os.Args[2:]); e != nil {
		return e
	}
	if f.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if op == "fetch" {
		return chain.Fetch(ctx, *state, *site, *port, *name, os.Stdout)
	}
	c, e := chain.LoadConfig(*config)
	if e != nil {
		return e
	}
	switch op {
	case "validate":
		fmt.Println("configuration valid")
		return nil
	case "check-copy":
		return chain.CheckCopy(c, *state, os.Stdout)
	case "init", "reset-admin":
		if e = chain.Init(c, *state, *bundle, op == "reset-admin"); e != nil {
			return e
		}
		fmt.Println("Credentials written to the requested private handover directory.")
		return nil
	case "renew-local":
		return chain.RenewLocal(c, *state, *bundle)
	case "serve":
		a, e := chain.Open(c, *state)
		if e != nil {
			return e
		}
		defer a.Close()
		return a.Serve(ctx, *state)
	default:
		return errors.New("unknown command")
	}
}
