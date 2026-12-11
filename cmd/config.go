package main

import (
	"context"
	"os"
	"os/signal"

	cli "github.com/pulseaiclub/pli"

	"github.com/damien1141/a1/internal/configserver"
	"github.com/damien1141/a1/internal/project"
	"github.com/damien1141/a1/internal/webserver"
)

var configCommand = cli.Command{
	Name: "config",
	Desc: "open the config editor (web app on a local port)",
	Long: "Open the config editor: starts the web app on 127.0.0.1 and opens /settings.",
	Run: func(_ []string, _ cli.Flags) error {
		return runConfigEditor()
	},
}

// runConfigEditor starts the web app (loopback only) on an ephemeral port
// and opens its /settings editor. The editor lives in the web bundle now;
// the standalone config.html page is retired.
func runConfigEditor() error {
	proj := project.GetDefaultProject()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	pageURL, closeServer, err := webserver.Start(ctx, proj, 0)
	if err != nil {
		return err
	}
	defer closeServer()

	configserver.OpenBrowser(ctx, pageURL+"/settings")

	<-ctx.Done()
	return nil
}
