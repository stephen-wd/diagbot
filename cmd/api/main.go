package main

import (
	"log"
	"net/http"

	"git.y9i.net/tools/diagbot/internal/api"
	"git.y9i.net/tools/diagbot/internal/config"
	"git.y9i.net/tools/diagbot/internal/store"
)

func main() {
	cfg := config.FromEnv()
	mem, err := store.OpenJSONStore(cfg.DataFile)
	if err != nil {
		log.Fatal(err)
	}
	srv := api.NewServer(cfg, mem)

	log.Printf("diagbot api listening on %s", cfg.Addr)
	if err := http.ListenAndServe(cfg.Addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
