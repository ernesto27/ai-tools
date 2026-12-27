package main

import (
	"flag"
	"log"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on")
	data := flag.String("data", "posts.json", "path to the post data file")
	flag.Parse()

	store, err := openStore(*data)
	if err != nil {
		log.Fatalf("open post store: %v", err)
	}
	server := &http.Server{
		Addr:              *addr,
		Handler:           newHandler(store),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("blog API listening on %s", *addr)
	log.Fatal(server.ListenAndServe())
}
