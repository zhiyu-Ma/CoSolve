package main

import (
	"bufio"
	"cosolve/internal/im/feishu"
	"embed"
	"encoding/json"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

var version = "dev"

//go:embed web/out
var assets embed.FS

func main() {
	addr := flag.String("listen", "127.0.0.1:8181", "HTTP address")
	dir := flag.String("data", "data", "data directory")
	user := flag.String("user", "", "add local user and read password from stdin")
	flag.BoolVar(&secureCookies, "secure-cookie", false, "only send session cookies via HTTPS")
	feishuEnabled := flag.Bool("feishu-stdin", false, "read Feishu configuration from stdin")
	flag.Parse()
	if *feishuEnabled && *user != "" {
		log.Fatal("cannot combine -user and -feishu-stdin")
	}
	a := open(*dir)
	defer a.close()
	if *user != "" {
		pass, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		a.addUser(*user, strings.TrimRight(pass, "\r\n"))
		return
	}
	mux := http.NewServeMux()
	a.routes(mux)
	if *feishuEnabled {
		if err := feishu.Register(mux, a.db, os.Stdin, nil); err != nil {
			log.Fatal(err)
		}
	} else {
		a.enableChannels(func(app, secret string) channelClient { return feishu.Client{App: app, Secret: secret} })
	}
	a.recoverRuns()
	go a.loop()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Row{"version": version, "status": "ok"})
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
