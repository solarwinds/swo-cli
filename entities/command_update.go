package entities

import (
	"strings"

	"github.com/urfave/cli/v2"

	"github.com/solarwinds/swo-cli/v2/config"
)

func runUpdate(ctx *cli.Context) error {
	opts := NewOptions()
	opts.ID = strings.TrimSpace(ctx.String("id"))
	opts.JSON = ctx.Bool("json")
	opts.Verbose = ctx.Bool(config.VerboseContextKey)
	opts.Token = ctx.String(config.TokenContextKey)
	opts.APIURL = ctx.String(config.APIURLContextKey)

	var tagStrings []string
	for _, name := range []string{"tag", "t"} {
		if tags, ok := ctx.Generic(name).(*rawStringSlice); ok && tags != nil {
			tagStrings = append(tagStrings, *tags...)
		}
	}
	if err := opts.ParseTags(tagStrings); err != nil {
		return err
	}
	if removeTags, ok := ctx.Generic("remove-tag").(*rawStringSlice); ok && removeTags != nil {
		if err := opts.ParseRemoveTags(*removeTags); err != nil {
			return err
		}
	}

	if err := opts.ValidateForUpdate(); err != nil {
		return err
	}

	client, err := NewClient(opts)
	if err != nil {
		return err
	}

	return client.UpdateEntity(ctx.Context)
}
