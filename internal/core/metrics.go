package core

import (
	"fmt"
	"net/http"
	"sync/atomic"
)

var (
	RequestsServed  uint64
	RequestErrors   uint64
	ActiveHookCalls uint64
)

func MetricsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "# HELP innowebix_requests_total Total HTTP requests\n")
	fmt.Fprintf(w, "# TYPE innowebix_requests_total counter\n")
	fmt.Fprintf(w, "innowebix_requests_total %d\n", atomic.LoadUint64(&RequestsServed))
	fmt.Fprintf(w, "# HELP innowebix_errors_total Total HTTP errors\n")
	fmt.Fprintf(w, "# TYPE innowebix_errors_total counter\n")
	fmt.Fprintf(w, "innowebix_errors_total %d\n", atomic.LoadUint64(&RequestErrors))
	fmt.Fprintf(w, "# HELP innowebix_active_hooks Active Python hook calls\n")
	fmt.Fprintf(w, "# TYPE innowebix_active_hooks gauge\n")
	fmt.Fprintf(w, "innowebix_active_hooks %d\n", atomic.LoadUint64(&ActiveHookCalls))
}
