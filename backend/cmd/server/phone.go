package server

import (
	"context"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"

	"github.com/tiredbooy/Rum/backend/internal/pkg/config"
	"github.com/tiredbooy/Rum/backend/internal/pkg/download"
)

const phonePort = "8787"

func startPhoneStatus(ctx context.Context, mgr *download.JobManager) {
	mux := http.NewServeMux()
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("X-Rum-Token")
		if tok == "" {
			tok = r.URL.Query().Get("token")
		}
		if !config.VerifyExtensionToken(tok) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<!doctype html><meta name=viewport content=\"width=device-width,initial-scale=1\"><title>Rum</title><h1>Rum</h1><ul>")
		for _, line := range mgr.RunningLines() {
			fmt.Fprintf(w, "<li>%s — %s</li>", html.EscapeString(line.Name), html.EscapeString(line.Detail))
		}
		fmt.Fprintf(w, "</ul>")
	})
	ln, err := net.Listen("tcp", "0.0.0.0:"+phonePort)
	if err != nil {
		log.Printf("phone status not started: %v", err)
		return
	}
	srv := &http.Server{Handler: mux}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	go func() {
		log.Printf("phone status on http://0.0.0.0:%s/status", phonePort)
		_ = srv.Serve(ln)
	}()
}
