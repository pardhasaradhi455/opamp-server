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
	flag.Parse()

	logger.Println("OpAMP Server starting...")

	opampSrv := opampsrv.NewServer(&data.AllAgents, emitMetrics)
	opampSrv.Start()

	logger.Println("OpAMP Server running...")

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
	<-interrupt

	logger.Println("OpAMP Server shutting down...")
	opampSrv.Stop()
}
