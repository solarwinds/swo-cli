package logs

import (
	"testing"

	"github.com/stretchr/testify/require"
	cli "github.com/urfave/cli/v2"
)

func TestGetCommandRejectsExplicitZeroLimit(t *testing.T) {
	app := &cli.App{Commands: []*cli.Command{NewLogsCommand()}}

	err := app.Run([]string{"swo", "logs", "get", "--limit", "0"})
	require.ErrorIs(t, err, errInvalidLimit)
}
