package main

import (
	"fmt"
	"os"

	"skills-hub/internal/desktop"
	"skills-hub/internal/platform"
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
	desktop.Run()
}
