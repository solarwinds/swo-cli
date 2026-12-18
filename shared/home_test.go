package shared

import (
	"errors"
	"os/user"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	errNoHome      = errors.New("$HOME is not defined")
	errUnknownUser = errors.New("unknown user")
)

func TestHomeDirFallsBackToUserDatabase(t *testing.T) {
	noEnv := func() (string, error) { return "", errNoHome }
	fromEnv := func() (string, error) { return "/env/home", nil }
	current := func() (*user.User, error) { return &user.User{HomeDir: "/passwd/home"}, nil }
	unknown := func() (*user.User, error) { return nil, errUnknownUser }
	noHomeDir := func() (*user.User, error) { return &user.User{}, nil }

	home, err := homeDir(fromEnv, current)
	require.NoError(t, err)
	require.Equal(t, "/env/home", home, "$HOME wins when set")

	home, err = homeDir(noEnv, current)
	require.NoError(t, err)
	require.Equal(t, "/passwd/home", home, "the user database is used when $HOME is unset")

	_, err = homeDir(noEnv, unknown)
	require.ErrorIs(t, err, errNoHome)

	_, err = homeDir(noEnv, noHomeDir)
	require.ErrorIs(t, err, errNoHome)
}
