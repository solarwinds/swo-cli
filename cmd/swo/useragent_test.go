package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIRequestsSendUserAgent(t *testing.T) {
	want := "swo-cli/" + version + " (" + runtime.GOOS + "/" + runtime.GOARCH + ")"

	tests := []struct {
		name string
		args []string
		body string
	}{
		{name: "logs get", args: []string{"logs", "get", "--limit", "1"}, body: `{"logs":[],"pageInfo":{}}`},
		{name: "entities list", args: []string{"entities", "list", "--type", "Service"}, body: `{"entities":[],"pageInfo":{}}`},
		{name: "entities list-types", args: []string{"entities", "list-types"}, body: `{"types":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mu sync.Mutex
			var got []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				got = append(got, r.Header.Get("User-Agent"))
				mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(server.Close)

			t.Setenv("SWO_API_URL", server.URL)
			t.Setenv("SWO_API_TOKEN", "test-token")

			app := newApp()
			app.Writer, app.ErrWriter = io.Discard, io.Discard
			args := append([]string{"swo", "-c", filepath.Join(t.TempDir(), "missing.yml")}, tt.args...)
			require.NoError(t, app.Run(args))

			mu.Lock()
			defer mu.Unlock()
			require.NotEmpty(t, got)
			for _, ua := range got {
				assert.Equal(t, want, ua)
			}
		})
	}
}
