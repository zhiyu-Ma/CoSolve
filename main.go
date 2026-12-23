package main

import (
	"embed"
	"encoding/json"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"time"
)

var version = "dev"

//go:embed web/out
var assets embed.FS

func main() {
	addr := flag.String("listen", "127.0.0.1:8181", "HTTP address")
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"version": version, "status": "ok"})
	})
	web, err := fs.Sub(assets, "web/out")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServerFS(web))
	log.Println("CoSolve", version, *addr)
	server := http.Server{Addr: *addr, Handler: http.NewCrossOriginProtection().Handler(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}
