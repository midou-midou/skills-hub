package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"skills-hub/internal/desktop"
	"skills-hub/internal/platform"
	"skills-hub/internal/skills"
)

func main() {
	if request, isHelper, err := platform.ParseHelperArgs(os.Args[1:]); isHelper {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := platform.RunHelper(request); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(platform.HelperExitCode(err))
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--headless" {
		svc, err := skills.Open(platform.BackgroundAuthorizer{})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer svc.Close()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		svc.RunBackground(ctx, nil)
		return
	}
	desktop.Run()
}
