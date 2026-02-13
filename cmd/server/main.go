package main

import (
	"log"
	"net/http"
	"os"

	"tf_view/internal/api"
	"tf_view/internal/icons"
	"tf_view/internal/parser"
	"tf_view/internal/store"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8090"
	}
	terraformDir := os.Getenv("TERRAFORM_DIR")
	if terraformDir == "" {
		terraformDir = "/app/terraform"
	}

	iconResolver := icons.NewResolver("icons")
	p := parser.New(iconResolver)
	s := store.New()

	mux := http.NewServeMux()
	api.New(p, s, terraformDir).Register(mux)
	mux.Handle("/", http.FileServer(http.Dir("web")))
	mux.Handle("/icons/", http.StripPrefix("/icons/", http.FileServer(http.Dir("icons"))))

	log.Printf("listening on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}
