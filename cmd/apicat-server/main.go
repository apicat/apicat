package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/apicat/apicat/v3/internal/cloud"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
func run() error {
	for _, name := range []string{"APICAT_DATABASE_URL", "APICAT_S3_BUCKET", "APICAT_S3_ACCESS_KEY", "APICAT_S3_SECRET_KEY"} {
		if os.Getenv(name) == "" {
			return fmt.Errorf("missing %s", name)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store, err := cloud.Open(ctx, os.Getenv("APICAT_DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("initialize PostgreSQL: %w", err)
	}
	defer store.Close()
	region := os.Getenv("APICAT_S3_REGION")
	if region == "" {
		region = "us-east-1"
	}
	objects := cloud.NewObjects(os.Getenv("APICAT_S3_ENDPOINT"), region, os.Getenv("APICAT_S3_BUCKET"), os.Getenv("APICAT_S3_ACCESS_KEY"), os.Getenv("APICAT_S3_SECRET_KEY"))
	handler, err := cloud.Handler(store, objects, os.Getenv("APICAT_OPEN_REGISTRATION") == "true", os.Getenv("APICAT_COOKIE_SECURE") != "false")
	if err != nil {
		return err
	}
	addr := os.Getenv("APICAT_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:20318"
	}
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(end)
	}()
	log.Printf("Serving apicat Cloud at %s", addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
