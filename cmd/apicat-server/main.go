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
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

type serverEnv map[string]string

func loadServerEnv() (serverEnv, error) {
	data, err := os.ReadFile(".env")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	values, err := godotenv.UnmarshalBytes(data)
	if err != nil {
		// The parser's error can include credentials from the file.
		return nil, errors.New("invalid .env syntax, check variable names and quotes")
	}
	return values, nil
}

func (env serverEnv) get(name string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return env[name]
}

func run() error {
	env, err := loadServerEnv()
	if err != nil {
		return err
	}
	for _, name := range []string{"APICAT_DATABASE_URL", "APICAT_S3_BUCKET", "APICAT_S3_ACCESS_KEY", "APICAT_S3_SECRET_KEY"} {
		if env.get(name) == "" {
			return fmt.Errorf("missing %s", name)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store, err := cloud.Open(ctx, env.get("APICAT_DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("initialize PostgreSQL: %w", err)
	}
	defer store.Close()
	region := env.get("APICAT_S3_REGION")
	if region == "" {
		region = "us-east-1"
	}
	objects := cloud.NewObjects(env.get("APICAT_S3_ENDPOINT"), region, env.get("APICAT_S3_BUCKET"), env.get("APICAT_S3_ACCESS_KEY"), env.get("APICAT_S3_SECRET_KEY"))
	handler, err := cloud.Handler(store, objects, env.get("APICAT_OPEN_REGISTRATION") == "true", env.get("APICAT_COOKIE_SECURE") != "false")
	if err != nil {
		return err
	}
	addr := env.get("APICAT_LISTEN")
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
