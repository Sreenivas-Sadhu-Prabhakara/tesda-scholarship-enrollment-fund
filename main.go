// Command tesda-scholarship-enrollment-fund keeps the record behind a TESDA
// scholarship billing packet: who was enrolled, how much training each of
// them actually attended against what the programme requires, what funds were
// released, and what receipt or returned balance accounts for every centavo
// of them.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything
// in a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, and no connection to
// T2MIS, BSRS or any other TESDA system.
//
// Two things this tool is not. It is not TESDA's prescribed packet format —
// no published form or field layout for the billing packet could be sourced,
// so the layout is this tool's own and every packet it produces is stamped a
// draft saying so. And it is not a document store: it holds the REFERENCE of
// an attendance sheet, a receipt, an assessment result or a billing
// statement, and never the document itself.
//
// The ledger is append-only. There is no way to edit or delete an entry, in
// the interface or in the API. A mistake is corrected by a new entry that
// names the one it supersedes and says why, and both stay in the record.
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
	addr := flag.String("addr", "127.0.0.1:20285", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./tesda-scholarship-enrollment-fund-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("tesda-scholarship-enrollment-fund: %v", err)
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

	// Nothing here names a scholar, a programme or an identifier. The log is
	// the one place a personal detail could leak into a terminal history or a
	// support screenshot, so no personal data is ever written to it.
	out := log.New(os.Stdout, "", 0)
	out.Printf("TESDA scholarship enrolment and fund-liquidation packager")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")
	out.Printf("  draft     the packet layout is this tool's own, not TESDA's prescribed format")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
