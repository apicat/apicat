package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"time"

	"github.com/apicat/apicat/v3/internal/cloudcli"
	"github.com/apicat/apicat/v3/internal/converter"
	"github.com/apicat/apicat/v3/internal/lint"
	"github.com/apicat/apicat/v3/internal/loader"
	"github.com/apicat/apicat/v3/internal/model"
	"github.com/apicat/apicat/v3/internal/project"
	"github.com/apicat/apicat/v3/internal/server"
	"github.com/apicat/apicat/v3/internal/watcher"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "check" {
		os.Exit(runCheck(os.Args[2:], os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "login", "create", "bind", "publish", "pull", "deps", "read", "docs":
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			err := cloudcli.Run(ctx, os.Args[1:])
			stop()
			if err != nil {
				fmt.Fprintln(os.Stderr, "Error:", err)
				os.Exit(1)
			}
			return
		}
	}
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: apicat-cli [flags] [spec-directory]\n       apicat-cli check [-json] [spec-directory]")
		fmt.Fprintln(flag.CommandLine.Output(), "Cloud: apicat-cli login <server-url> <email> [--password-stdin] | bind <project-url> | publish [spec-directory]")
		fmt.Fprintln(flag.CommandLine.Output(), "       apicat-cli create <name> [--server <url>] [--team <name-or-id> | --personal] [--publish [spec-directory]]")
		fmt.Fprintln(flag.CommandLine.Output(), "Docs: apicat-cli deps add <alias> <project-url> | docs | read <alias-or-url> [route-id]")
		fmt.Fprintln(flag.CommandLine.Output(), "Sync: apicat-cli pull [--continue] [spec-directory]")
		flag.PrintDefaults()
	}
	port := flag.Int("port", 20317, "port to listen on")
	host := flag.String("host", "127.0.0.1", "host to bind to")
	watch := flag.Bool("watch", false, "reload when spec files in the directory change")
	flag.Parse()

	var dir string
	if flag.NArg() >= 1 {
		dir = flag.Arg(0)
	} else {
		// Project mode: resolve local or fallback settings, then the default directory.
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: cannot determine working directory: %v\n", err)
			os.Exit(1)
		}
		dir, err = project.DirFor(cwd)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if _, statErr := os.Stat(dir); statErr != nil {
			fmt.Fprintf(os.Stderr, "Error: no apicat project for %s\n", cwd)
			fmt.Fprintf(os.Stderr, "Expected a spec at %s/openapi.yaml (or .yml/.json).\n", dir)
			fmt.Fprintf(os.Stderr, "Create it there, or pass a spec directory explicitly: apicat-cli [flags] <spec-directory>\n")
			os.Exit(1)
		}
		fmt.Printf("Project %s\nSpec dir %s\n", cwd, dir)
	}

	loadDoc := func() (*model.APIDoc, error) {
		docModel, err := loader.Load(dir)
		if err != nil {
			return nil, err
		}
		doc, err := converter.Convert(docModel)
		if err != nil {
			return nil, err
		}
		lint.Annotate(doc)
		return doc, nil
	}

	apiDoc, err := loadDoc()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	var current atomic.Pointer[model.APIDoc]
	current.Store(apiDoc)

	if *watch {
		go func() {
			err := watcher.Watch(dir, 300*time.Millisecond, func() {
				doc, err := loadDoc()
				if err != nil {
					log.Printf("spec reload failed, keeping previous version: %v", err)
					return
				}
				current.Store(doc)
				log.Printf("spec reloaded")
			})
			if err != nil {
				log.Printf("watch disabled: %v", err)
			}
		}()
		fmt.Printf("Watching %s for changes\n", dir)
	}

	if err := server.Start(current.Load, dir, *host, *port); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
