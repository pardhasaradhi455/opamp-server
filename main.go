package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/pardhasaradhi455/opamp-server/data"
	"github.com/pardhasaradhi455/opamp-server/opampsrv"
)

var logger = log.New(log.Default().Writer(), "[MAIN] ", log.Default().Flags()|log.Lmsgprefix|log.Lmicroseconds)

func main() {
	var emitMetrics bool
	flag.BoolVar(&emitMetrics, "emit-metrics", false, "Emit metrics to stdout.")

	var noTLS bool
	flag.BoolVar(&noTLS, "no-tls", false, "Serve the OpAMP endpoint without TLS, accepting plaintext (ws://) connections. Useful when testing OpAMP clients that do not support TLS yet.")

	flag.Parse()

	logger.Println("OpAMP Server starting...")

	opampSrv := opampsrv.NewServer(&data.AllAgents, emitMetrics)
	opampSrv.Start(noTLS)

	logger.Println("OpAMP Server running...")

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
	<-interrupt

	logger.Println("OpAMP Server shutting down...")
	opampSrv.Stop()
}
