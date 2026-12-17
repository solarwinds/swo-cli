package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSignalExitCode(t *testing.T) {
	assert.Equal(t, 130, signalExitCode(syscall.SIGINT))
	assert.Equal(t, 130, signalExitCode(os.Interrupt))
	assert.Equal(t, 143, signalExitCode(syscall.SIGTERM))
}

func TestNotifyContextReportsSignal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sending signals to the current process is not supported on Windows")
	}

	ctx, received, stop := notifyContext(context.Background(), syscall.SIGTERM)
	t.Cleanup(stop)
	assert.Nil(t, received())

	p, err := os.FindProcess(os.Getpid())
	require.NoError(t, err)
	require.NoError(t, p.Signal(syscall.SIGTERM))

	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("context was not cancelled by SIGTERM")
	}
	assert.Equal(t, syscall.SIGTERM, received())
	assert.Equal(t, 143, signalExitCode(received()))
}

func TestNotifyContextStopWithoutSignal(t *testing.T) {
	ctx, received, stop := notifyContext(context.Background(), syscall.SIGTERM)
	stop()
	stop()

	assert.ErrorIs(t, ctx.Err(), context.Canceled)
	assert.Nil(t, received())
}

func TestInstallSkillNeedsNoToken(t *testing.T) {
	t.Setenv("SWO_API_TOKEN", "")
	t.Setenv("SWO_API_URL", "")
	dir := t.TempDir()

	app := newApp()
	app.Writer, app.ErrWriter = io.Discard, io.Discard
	err := app.Run([]string{"swo", "-c", filepath.Join(dir, "missing.yml"), "install-skill", "--dir", dir})
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(dir, ".claude", "skills", "swo", "SKILL.md"))

	for _, help := range []string{"help", "h"} {
		require.NoError(t, app.Run([]string{"swo", "-c", filepath.Join(dir, "missing.yml"), help, "install-skill"}), help)
	}

	err = app.Run([]string{"swo", "-c", filepath.Join(dir, "missing.yml"), "logs", "get", "x"})
	assert.ErrorContains(t, err, "failed to find token", "other commands still need a token")
}
