package main

import (
	"amdl/internal/app"
	"amdl/internal/live"
	"os"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--musicdl-live" {
		if err := live.Serve(os.Args[2:], os.Stdin, os.Stdout); err != nil {
			os.Exit(live.ExitStatus(err))
		}
		return
	}
	app.Main()
}
