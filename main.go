package main

import (
	"log"
	"net/http"
)

func main() {
	port := "8080"

	handler := http.NewServeMux()
	handler.Handle("/", http.FileServer(http.Dir(".")))
	server := http.Server{
		Addr: ":" + port,
		Handler: handler,
	}
	log.Printf("Serving files at :%s...", port)
	log.Fatal(server.ListenAndServe())
}
