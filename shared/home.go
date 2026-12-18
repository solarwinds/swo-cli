package shared

import (
	"os"
	"os/user"
)

// HomeDir returns the home directory from the environment, falling back to the
// user database when $HOME is unset (e.g. under cron or systemd).
func HomeDir() (string, error) { return homeDir(os.UserHomeDir, user.Current) }

func homeDir(fromEnv func() (string, error), current func() (*user.User, error)) (string, error) {
	home, envErr := fromEnv()
	if envErr == nil {
		return home, nil
	}
	u, err := current()
	if err != nil || u.HomeDir == "" {
		return "", envErr
	}
	return u.HomeDir, nil
}
