package entities

import (
	"strings"

	"github.com/urfave/cli/v2"

	"github.com/solarwinds/swo-cli/v2/config"
)

func runGet(ctx *cli.Context) error {
	opts := NewOptions()
	opts.ID = strings.TrimSpace(ctx.String("id"))
	opts.JSON = ctx.Bool("json")
	opts.Verbose = ctx.Bool(config.VerboseContextKey)
	opts.Token = ctx.String(config.TokenContextKey)
	opts.APIURL = ctx.String(config.APIURLContextKey)

	if err := opts.ValidateForGet(); err != nil {
		return err
	}

	client, err := NewClient(opts)
	if err != nil {
		return err
	}

	return client.GetEntity(ctx.Context)
}
