package entities

import (
	"strings"

	"github.com/urfave/cli/v2"
)

const updateDescription = `Sets (--tag) and removes (--remove-tag) entity tags.

Only the given tags are sent; other tags are left as they are. Removing a tag
that is not set is not an error. Reads (entities get) can lag a few seconds
behind updates.`

// rawStringSlice collects repeated flag values without splitting them on commas.
type rawStringSlice []string

func (s *rawStringSlice) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func (s *rawStringSlice) String() string {
	return strings.Join(*s, ", ")
}

// NewEntitiesCommand creates the entities command
func NewEntitiesCommand() *cli.Command {
	return &cli.Command{
		Name:  "entities",
		Usage: "Retrieve and manage entities from SolarWinds Observability",
		Subcommands: []*cli.Command{
			{
				Name:   "list",
				Usage:  "List entities by type",
				Action: runList,
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "type",
						Aliases:  []string{"t"},
						Usage:    "Filter entities by type (required)",
						Required: true,
					},
					&cli.StringFlag{
						Name:    "name",
						Aliases: []string{"n"},
						Usage:   "Filter entities by name",
					},
					&cli.BoolFlag{
						Name:    "json",
						Aliases: []string{"j"},
						Usage:   "Output in JSON format",
					},
				},
			},
			{
				Name:   "get",
				Usage:  "Get entity by ID",
				Action: runGet,
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "id",
						Usage:    "Entity ID (required)",
						Required: true,
					},
					&cli.BoolFlag{
						Name:    "json",
						Aliases: []string{"j"},
						Usage:   "Output in JSON format",
					},
				},
			},
			{
				Name:        "update",
				Usage:       "Update entity tags",
				Description: updateDescription,
				Action:      runUpdate,
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "id",
						Usage:    "Entity ID (required)",
						Required: true,
					},
					// -t is a separate hidden flag: urfave/cli copies a set value to its aliases, which would duplicate entries in rawStringSlice.
					&cli.GenericFlag{
						Name:  "tag",
						Usage: "Tag to set in key=value format; the value may contain commas (can be specified multiple times, short form -t)",
						Value: &rawStringSlice{},
					},
					&cli.GenericFlag{
						Name:   "t",
						Hidden: true,
						Value:  &rawStringSlice{},
					},
					&cli.GenericFlag{
						Name:  "remove-tag",
						Usage: "Tag key to remove (can be specified multiple times)",
						Value: &rawStringSlice{},
					},
					&cli.BoolFlag{
						Name:    "json",
						Aliases: []string{"j"},
						Usage:   "Output in JSON format",
					},
				},
			},
			{
				Name:   "list-types",
				Usage:  "List all available entity types",
				Action: runListTypes,
				Flags: []cli.Flag{
					&cli.BoolFlag{
						Name:    "json",
						Aliases: []string{"j"},
						Usage:   "Output in JSON format",
					},
				},
			},
		},
	}
}
