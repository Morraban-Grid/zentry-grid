// Command echo is a demo upstream that reports what the gateway sent to it.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		log.Fatal("HTTP_ADDR is not set")
	}
	srv := &http.Server{
		Addr:              addr,
		ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"method":     r.Method,
				"path":       r.URL.Path,
				"user_id":    r.Header.Get("X-User-ID"),
				"user_roles": r.Header.Get("X-User-Roles"),
			})
		}),
	}
	log.Fatal(srv.ListenAndServe())
}
