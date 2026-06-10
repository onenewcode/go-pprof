package main

import (
	"log"
	"os"

	"go-pprof/internal/server"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if err := server.NewRouter().Run(":" + port); err != nil {
		log.Fatal(err)
	}
}
