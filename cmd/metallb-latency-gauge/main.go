package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/rahmankhanjohn/failover-budget-go/internal/metallb"
)

var (
	addr      = flag.String("addr", ":8080", "HTTP address for metrics server")
	watchAddr = flag.String("watch-addr", "", "Metallb speaker address (optional)")
	watchPath = flag.String("watch-path", "/events", "Path to watch for failover events")
)

func main() {
	flag.Parse()

	gauge := metallb.NewLatencyGauge()
	http.Handle("/metrics", gauge.HTTPHandler())

	go func() {
		log.Printf("Metallb latency gauge listening on %s/metrics", *addr)
		if err := http.ListenAndServe(*addr, nil); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	}()

	if *watchAddr != "" {
		go watchFailoverEvents(gauge)
	}

	// Wait for shutdown signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan)
	<-sigChan

	log.Println("Shutting down...")
}

// watchFailoverEvents consumes failover events from a Metallb event stream
func watchFailoverEvents(gauge *metallb.LatencyGauge) {
	url := fmt.Sprintf("%s%s", *watchAddr, *watchPath)
	for {
		resp, err := http.Get(url)
		if err != nil {
			log.Printf("Error connecting to watch endpoint: %v", err)
			time.Sleep(10 * time.Second)
			continue
		}

		if err := json.NewEncoder(os.Stderr).Encode(resp.Body); err != nil {
			log.Printf("Error encoding response: %v", err)
		}

		resp.Body.Close()
		time.Sleep(5 * time.Second)
	}
}