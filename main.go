// Command supplier-price-compare-landed keeps every supplier's standing price
// for every staple a shop buys, puts them all on one stated footing — tax,
// pack size, trade discount, free goods and carriage — and builds the week's
// buy-list from the result.
//
// It answers the question a kirana or sari-sari owner cannot hold in their
// head: which of five sources is actually cheapest on each item this week, once
// "buy ten get one free" and a two-hundred-rupee delivery charge are counted.
// It answers it two ways, because routing each item to its cheapest source and
// taking the whole list from one supplier are different orders with different
// totals, and the split is not always the cheaper one.
//
// Where two prices cannot be put on the same footing — a case with no stated
// size, a rate inclusive of a tax nobody named, a supplier whose carriage is
// anybody's guess — it refuses to compare them and says why, rather than
// guessing and sending the week's money to the wrong supplier.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, no price feed.
//
// The data file holds five suppliers' rates to one shop, which is commercially
// sensitive to all of them. It is written readable by its owner and nobody
// else, and it never leaves the machine.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./supplier-price-compare-landed-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("supplier-price-compare-landed: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Supplier price compare (landed)")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  private   your suppliers' rates stay in that file, readable by you alone")
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
