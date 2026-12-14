package logs

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/solarwinds/swo-cli/v2/shared"
)

// pagedServer serves pageSizes[i] logs on page i and links each page to the next.
func pagedServer(t *testing.T, pageSizes []int, requests *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		resp := getLogsResponse{}
		for i := range pageSizes[page] {
			resp.Logs = append(resp.Logs, log{Time: time.Unix(0, 0), Message: fmt.Sprintf("p%d-%d", page, i)})
		}
		if page+1 < len(pageSizes) {
			resp.NextPage = fmt.Sprintf("/v1/logs?page=%d", page+1)
		}
		writePage(t, w, resp)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestRunLimit(t *testing.T) {
	testCases := []struct {
		name         string
		pageSizes    []int
		limit        int
		wantLines    int
		wantRequests int32
		wantHint     bool
	}{
		{name: "limit inside a page", pageSizes: []int{5, 5}, limit: 3, wantLines: 3, wantRequests: 1, wantHint: true},
		{name: "limit spans pages", pageSizes: []int{5, 5, 5}, limit: 7, wantLines: 7, wantRequests: 2, wantHint: true},
		{name: "limit higher than total", pageSizes: []int{5, 5}, limit: 20, wantLines: 10, wantRequests: 2, wantHint: false},
		{name: "limit equals total", pageSizes: []int{5, 5}, limit: 10, wantLines: 10, wantRequests: 2, wantHint: false},
		{name: "limit ends on page boundary", pageSizes: []int{5, 5}, limit: 5, wantLines: 5, wantRequests: 1, wantHint: true},
	}

	for _, tc := range testCases {
		for _, jsonOutput := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s json=%t", tc.name, jsonOutput), func(t *testing.T) {
				var requests atomic.Int32
				server := pagedServer(t, tc.pageSizes, &requests)

				opts := &Options{
					BaseOptions: shared.BaseOptions{Token: "secret-token", APIURL: server.URL},
					json:        jsonOutput,
					limit:       tc.limit,
					limitSet:    true,
				}
				require.NoError(t, opts.Init(nil))
				client, err := NewClient(opts)
				require.NoError(t, err)
				var stdout, stderr bytes.Buffer
				client.output = &stdout
				client.errOutput = &stderr

				require.NoError(t, client.Run(context.Background()))

				lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
				require.Len(t, lines, tc.wantLines)
				require.Equal(t, tc.wantRequests, requests.Load())
				if tc.wantHint {
					require.Contains(t, stderr.String(), fmt.Sprintf("limited to %d results", tc.limit))
				} else {
					require.Empty(t, stderr.String())
				}
			})
		}
	}
}
