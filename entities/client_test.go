package entities

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/solarwinds/swo-cli/v2/shared"
)

var (
	testEntities = []Entity{
		{
			ID:            "e-1234567890",
			Type:          "SyslogHost",
			Name:          "test-host-1",
			DisplayName:   "Test Host 1",
			CreatedTime:   "2024-01-01T00:00:00Z",
			UpdatedTime:   "2024-01-02T00:00:00Z",
			LastSeenTime:  "2024-01-03T00:00:00Z",
			InMaintenance: false,
			Tags: map[string]*string{
				"environment": stringPtr("production"),
				"team":        stringPtr("backend"),
			},
			Attributes: map[string]interface{}{
				"hostname": "test-host-1.example.com",
				"os":       "linux",
			},
		},
		{
			ID:            "e-9876543210",
			Type:          "Service",
			Name:          "test-service-1",
			DisplayName:   "Test Service 1",
			CreatedTime:   "2024-01-01T00:00:00Z",
			UpdatedTime:   "2024-01-02T00:00:00Z",
			LastSeenTime:  "2024-01-03T00:00:00Z",
			InMaintenance: true,
			Tags: map[string]*string{
				"environment": stringPtr("staging"),
				"version":     stringPtr("1.2.3"),
			},
		},
	}
	testTypes = []string{"Service", "ServiceInstance", "KubernetesCluster", "SyslogHost"}
)

func stringPtr(s string) *string {
	return &s
}

func TestNewClient(t *testing.T) {
	opts := NewOptions()
	opts.Token = "test-token"
	opts.APIURL = "https://api.example.com"

	client, err := NewClient(opts)
	require.NoError(t, err)
	require.NotNil(t, client)
	require.Equal(t, opts, client.opts)
}

func TestOptions_ParseTags(t *testing.T) {
	testCases := []struct {
		name        string
		tagStrings  []string
		expected    map[string]string
		expectError bool
	}{
		{
			name:       "valid tags",
			tagStrings: []string{"env=production", "team=backend", "version=1.2.3"},
			expected: map[string]string{
				"env":     "production",
				"team":    "backend",
				"version": "1.2.3",
			},
			expectError: false,
		},
		{
			name:       "tags with spaces",
			tagStrings: []string{"env = production ", " team = backend"},
			expected: map[string]string{
				"env":  "production",
				"team": "backend",
			},
			expectError: false,
		},
		{
			name:        "invalid tag format",
			tagStrings:  []string{"invalid-tag"},
			expectError: true,
		},
		{
			name:        "empty key",
			tagStrings:  []string{"=value"},
			expectError: true,
		},
		{
			name:       "empty value allowed",
			tagStrings: []string{"key="},
			expected: map[string]string{
				"key": "",
			},
			expectError: false,
		},
		{
			name:       "tag with equals in value",
			tagStrings: []string{"config=key=value"},
			expected: map[string]string{
				"config": "key=value",
			},
			expectError: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := NewOptions()
			err := opts.ParseTags(tc.tagStrings)

			if tc.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.expected, opts.Tags)
			}
		})
	}
}

func TestOptions_Validate(t *testing.T) {
	t.Run("ValidateForGet", func(t *testing.T) {
		// Valid case
		opts := NewOptions()
		opts.ID = "e-1234567890"
		require.NoError(t, opts.ValidateForGet())

		// Invalid case - empty ID
		opts.ID = ""
		require.Error(t, opts.ValidateForGet())

		// Invalid case - whitespace only ID
		opts.ID = "   "
		require.Error(t, opts.ValidateForGet())
	})

	t.Run("ValidateForList", func(t *testing.T) {
		// Valid case
		opts := NewOptions()
		opts.Type = "Service"
		require.NoError(t, opts.ValidateForList())

		// Invalid case - empty type
		opts.Type = ""
		require.Error(t, opts.ValidateForList())

		// Invalid case - whitespace only type
		opts.Type = "   "
		require.Error(t, opts.ValidateForList())
	})

	t.Run("ValidateForUpdate", func(t *testing.T) {
		// Valid case
		opts := NewOptions()
		opts.ID = "e-1234567890"
		opts.Tags = map[string]string{"env": "production"}
		require.NoError(t, opts.ValidateForUpdate())

		// Invalid case - empty ID
		opts.ID = ""
		require.Error(t, opts.ValidateForUpdate())

		// Invalid case - no tags
		opts.ID = "e-1234567890"
		opts.Tags = map[string]string{}
		require.Error(t, opts.ValidateForUpdate())
	})
}

func TestPrepareListRequest(t *testing.T) {
	testCases := []struct {
		name           string
		options        *Options
		nextPage       string
		expectedParams map[string]string
	}{
		{
			name: "basic list request",
			options: &Options{
				Type: "Service",
				BaseOptions: shared.BaseOptions{
					Token:  "test-token",
					APIURL: "https://api.example.com"},
			},
			nextPage: "",
			expectedParams: map[string]string{
				"type": "Service",
			},
		},
		{
			name: "list with name filter",
			options: &Options{
				Type: "Service",
				Name: "test-service",
				BaseOptions: shared.BaseOptions{
					Token:  "test-token",
					APIURL: "https://api.example.com"},
			},
			nextPage: "",
			expectedParams: map[string]string{
				"type": "Service",
				"name": "test-service",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client, err := NewClient(tc.options)
			require.NoError(t, err)

			request, err := client.prepareListRequest(context.Background(), tc.nextPage)
			require.NoError(t, err)

			values := request.URL.Query()
			for k, v := range tc.expectedParams {
				require.Equal(t, v, values.Get(k))
			}

			// Check headers
			require.Equal(t, "Bearer test-token", request.Header.Get("Authorization"))
			require.Equal(t, "application/json", request.Header.Get("Accept"))
		})
	}
}

func TestPrepareGetRequest(t *testing.T) {
	opts := &Options{
		ID: "e-1234567890",
		BaseOptions: shared.BaseOptions{
			Token:  "test-token",
			APIURL: "https://api.example.com"},
	}

	client, err := NewClient(opts)
	require.NoError(t, err)

	request, err := client.prepareGetRequest(context.Background())
	require.NoError(t, err)

	expectedURL := "https://api.example.com/v1/entities/e-1234567890"
	require.Equal(t, expectedURL, request.URL.String())
	require.Equal(t, "GET", request.Method)
	require.Equal(t, "Bearer test-token", request.Header.Get("Authorization"))
	require.Equal(t, "application/json", request.Header.Get("Accept"))
}

func TestPrepareUpdateRequest(t *testing.T) {
	opts := &Options{
		ID: "e-1234567890",
		BaseOptions: shared.BaseOptions{
			Token:  "test-token",
			APIURL: "https://api.example.com"},
		Tags: map[string]string{"env": "production", "team": "backend"},
	}

	entity := &Entity{
		ID:   "e-1234567890",
		Type: "Service",
		Tags: map[string]*string{
			"existing": stringPtr("value"),
		},
	}

	client, err := NewClient(opts)
	require.NoError(t, err)

	request, err := client.prepareUpdateRequest(context.Background(), entity, client.tagChanges())
	require.NoError(t, err)

	expectedURL := "https://api.example.com/v1/entities/e-1234567890"
	require.Equal(t, expectedURL, request.URL.String())
	require.Equal(t, "PUT", request.Method)
	require.Equal(t, "Bearer test-token", request.Header.Get("Authorization"))
	require.Equal(t, "application/json", request.Header.Get("Content-Type"))
	require.Equal(t, "application/json", request.Header.Get("Accept"))

	// Check that entity tags were updated
	body, err := io.ReadAll(request.Body)
	require.NoError(t, err)

	var updatedEntity Entity
	err = json.Unmarshal(body, &updatedEntity)
	require.NoError(t, err)

	require.Equal(t, "production", *updatedEntity.Tags["env"])
	require.Equal(t, "backend", *updatedEntity.Tags["team"])
	require.NotContains(t, updatedEntity.Tags, "existing")
}

func TestPrepareListTypesRequest(t *testing.T) {
	opts := &Options{
		BaseOptions: shared.BaseOptions{
			Token:  "test-token",
			APIURL: "https://api.example.com"},
	}

	client, err := NewClient(opts)
	require.NoError(t, err)

	request, err := client.prepareListTypesRequest(context.Background())
	require.NoError(t, err)

	expectedURL := "https://api.example.com/v1/metadata/entities/types"
	require.Equal(t, expectedURL, request.URL.String())
	require.Equal(t, "GET", request.Method)
	require.Equal(t, "Bearer test-token", request.Header.Get("Authorization"))
	require.Equal(t, "application/json", request.Header.Get("Accept"))
}

func TestListEntities(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/entities", r.URL.Path)
		require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))

		response := listEntitiesResponse{
			Entities: testEntities,
			pageInfo: pageInfo{NextPage: ""},
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("Failed to encode response: %v", err)
			return
		}
	}))
	defer server.Close()

	opts := &Options{
		Type: "Service",
		BaseOptions: shared.BaseOptions{
			Token:  "test-token",
			APIURL: server.URL},
		JSON: false,
	}

	client, err := NewClient(opts)
	require.NoError(t, err)

	// Capture output
	tempFile, err := os.CreateTemp("", "test-output")
	require.NoError(t, err)
	defer func() {
		if err := os.Remove(tempFile.Name()); err != nil && !os.IsNotExist(err) {
			t.Logf("Failed to cleanup temp file: %v", err)
		}
	}()
	defer func() {
		if err := tempFile.Close(); err != nil {
			t.Logf("Failed to close temp file: %v", err)
		}
	}()

	client.output = tempFile

	err = client.ListEntities(context.Background())
	require.NoError(t, err)

	// Read and verify output
	_, err = tempFile.Seek(0, 0)
	require.NoError(t, err)
	output, err := io.ReadAll(tempFile)
	require.NoError(t, err)

	outputStr := string(output)
	require.Contains(t, outputStr, "e-1234567890")
	require.Contains(t, outputStr, "SyslogHost")
	require.Contains(t, outputStr, "test-host-1")
}

func TestGetEntity(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/entities/e-1234567890", r.URL.Path)
		require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(testEntities[0]); err != nil {
			t.Errorf("Failed to encode response: %v", err)
			return
		}
	}))
	defer server.Close()

	opts := &Options{
		ID: "e-1234567890",
		BaseOptions: shared.BaseOptions{
			Token:  "test-token",
			APIURL: server.URL},
		JSON: false,
	}

	client, err := NewClient(opts)
	require.NoError(t, err)

	// Capture output
	tempFile, err := os.CreateTemp("", "test-output")
	require.NoError(t, err)
	defer func() {
		if err := os.Remove(tempFile.Name()); err != nil && !os.IsNotExist(err) {
			t.Logf("Failed to cleanup temp file: %v", err)
		}
	}()
	defer func() {
		if err := tempFile.Close(); err != nil {
			t.Logf("Failed to close temp file: %v", err)
		}
	}()

	client.output = tempFile

	err = client.GetEntity(context.Background())
	require.NoError(t, err)

	// Read and verify output
	_, err = tempFile.Seek(0, 0)
	require.NoError(t, err)
	output, err := io.ReadAll(tempFile)
	require.NoError(t, err)

	outputStr := string(output)
	require.Contains(t, outputStr, "ID: e-1234567890")
	require.Contains(t, outputStr, "Type: SyslogHost")
	require.Contains(t, outputStr, "Name: test-host-1")
	require.Contains(t, outputStr, "InMaintenance: false")
}

func TestUpdateEntity(t *testing.T) {
	// Track requests
	var getRequest, putRequest *http.Request

	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			getRequest = r
			require.Equal(t, "/v1/entities/e-1234567890", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(testEntities[0]); err != nil {
				t.Errorf("Failed to encode response: %v", err)
				return
			}
		case "PUT":
			putRequest = r
			require.Equal(t, "/v1/entities/e-1234567890", r.URL.Path)
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	defer server.Close()

	opts := &Options{
		ID: "e-1234567890",
		BaseOptions: shared.BaseOptions{
			Token:  "test-token",
			APIURL: server.URL},
		Tags: map[string]string{"newTag": "newValue"},
		JSON: false,
	}

	client, err := NewClient(opts)
	require.NoError(t, err)

	// Capture output
	tempFile, err := os.CreateTemp("", "test-output")
	require.NoError(t, err)
	defer func() {
		if err := os.Remove(tempFile.Name()); err != nil && !os.IsNotExist(err) {
			t.Logf("Failed to cleanup temp file: %v", err)
		}
	}()
	defer func() {
		if err := tempFile.Close(); err != nil {
			t.Logf("Failed to close temp file: %v", err)
		}
	}()

	client.output = tempFile

	err = client.UpdateEntity(context.Background())
	require.NoError(t, err)

	// Verify both requests were made
	require.NotNil(t, getRequest)
	require.NotNil(t, putRequest)

	// Read and verify output
	_, err = tempFile.Seek(0, 0)
	require.NoError(t, err)
	output, err := io.ReadAll(tempFile)
	require.NoError(t, err)

	outputStr := string(output)
	require.Contains(t, outputStr, "Entity e-1234567890 updated successfully")
}

func TestListTypes(t *testing.T) {
	// Create mock server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/metadata/entities/types", r.URL.Path)
		require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))

		response := listTypesResponse{Types: testTypes}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("Failed to encode response: %v", err)
			return
		}
	}))
	defer server.Close()

	opts := &Options{
		BaseOptions: shared.BaseOptions{
			Token:  "test-token",
			APIURL: server.URL},
		JSON: false,
	}

	client, err := NewClient(opts)
	require.NoError(t, err)

	// Capture output
	tempFile, err := os.CreateTemp("", "test-output")
	require.NoError(t, err)
	defer func() {
		if err := os.Remove(tempFile.Name()); err != nil && !os.IsNotExist(err) {
			t.Logf("Failed to cleanup temp file: %v", err)
		}
	}()
	defer func() {
		if err := tempFile.Close(); err != nil {
			t.Logf("Failed to close temp file: %v", err)
		}
	}()

	client.output = tempFile

	err = client.ListTypes(context.Background())
	require.NoError(t, err)

	// Read and verify output
	_, err = tempFile.Seek(0, 0)
	require.NoError(t, err)
	output, err := io.ReadAll(tempFile)
	require.NoError(t, err)

	outputStr := string(output)
	for _, entityType := range testTypes {
		require.Contains(t, outputStr, entityType)
	}
}

func TestJSONOutput(t *testing.T) {
	// Test JSON output for ListEntities
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		response := listEntitiesResponse{
			Entities: testEntities[:1], // Just one entity for simpler testing
			pageInfo: pageInfo{NextPage: ""},
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("Failed to encode response: %v", err)
			return
		}
	}))
	defer server.Close()

	opts := &Options{
		Type: "Service",
		BaseOptions: shared.BaseOptions{
			Token:  "test-token",
			APIURL: server.URL},
		JSON: true,
	}

	client, err := NewClient(opts)
	require.NoError(t, err)

	// Capture output
	tempFile, err := os.CreateTemp("", "test-output")
	require.NoError(t, err)
	defer func() {
		if err := os.Remove(tempFile.Name()); err != nil && !os.IsNotExist(err) {
			t.Logf("Failed to cleanup temp file: %v", err)
		}
	}()
	defer func() {
		if err := tempFile.Close(); err != nil {
			t.Logf("Failed to close temp file: %v", err)
		}
	}()

	client.output = tempFile

	err = client.ListEntities(context.Background())
	require.NoError(t, err)

	// Read and verify output is valid JSON
	_, err = tempFile.Seek(0, 0)
	require.NoError(t, err)
	output, err := io.ReadAll(tempFile)
	require.NoError(t, err)

	// Should be valid JSON
	var entity Entity
	trimmed := strings.TrimSpace(string(output))
	err = json.Unmarshal([]byte(trimmed), &entity)
	require.NoError(t, err)
	require.Equal(t, "e-1234567890", entity.ID)
}

func TestErrorHandling(t *testing.T) {
	// Test API error response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		if _, err := w.Write([]byte("Unauthorized")); err != nil {
			t.Errorf("Failed to write response: %v", err)
			return
		}
	}))
	defer server.Close()

	opts := &Options{
		Type: "Service",
		BaseOptions: shared.BaseOptions{
			Token:  "test-token",
			APIURL: server.URL},
	}

	client, err := NewClient(opts)
	require.NoError(t, err)

	err = client.ListEntities(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "401")
}

// updateServer serves a fixed GET body and records PUT requests for assertions on the test goroutine.
type updateServer struct {
	*httptest.Server
	mu       sync.Mutex
	puts     int
	method   string
	ctype    string
	hasAuth  bool
	rawBody  []byte
	readErrs []error
}

func newUpdateServer(t *testing.T, getBody string) *updateServer {
	t.Helper()
	s := &updateServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, getBody)
			return
		}
		body, err := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.puts++
		s.method = r.Method
		s.ctype = r.Header.Get("Content-Type")
		s.hasAuth = r.Header.Get("Authorization") != ""
		s.rawBody = body
		if err != nil {
			s.readErrs = append(s.readErrs, err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *updateServer) requirePut(t *testing.T) map[string]any {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	require.Equal(t, 1, s.puts)
	require.Empty(t, s.readErrs)
	require.Equal(t, http.MethodPut, s.method)
	require.Equal(t, "application/json", s.ctype)
	require.True(t, s.hasAuth)
	var body map[string]any
	require.NoError(t, json.Unmarshal(s.rawBody, &body))
	return body
}

func (s *updateServer) putCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.puts
}

func entityJSON(t *testing.T, entity Entity) string {
	t.Helper()
	data, err := json.Marshal(entity)
	require.NoError(t, err)
	return string(data)
}

func newOutputFile(t *testing.T) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "output")
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func readOutputFile(t *testing.T, f *os.File) string {
	t.Helper()
	_, err := f.Seek(0, 0)
	require.NoError(t, err)
	data, err := io.ReadAll(f)
	require.NoError(t, err)
	return string(data)
}

// updateAgainst runs UpdateEntity against server and returns stdout and the error.
func updateAgainst(t *testing.T, server *updateServer, opts *Options) (string, error) {
	t.Helper()
	opts.BaseOptions = shared.BaseOptions{Token: "test-token", APIURL: server.URL}
	client, err := NewClient(opts)
	require.NoError(t, err)
	client.output = newOutputFile(t)

	err = client.UpdateEntity(context.Background())
	return readOutputFile(t, client.output), err
}

func TestUpdateEntityJSONOutput(t *testing.T) {
	id := `e-"quoted"\id`
	entity := testEntities[0]
	entity.ID = id
	server := newUpdateServer(t, entityJSON(t, entity))

	stdout, err := updateAgainst(t, server, &Options{ID: id, Tags: map[string]string{"a": "b"}, JSON: true})
	require.NoError(t, err)

	require.True(t, strings.HasSuffix(stdout, "}\n"), "output must end with a real newline: %q", stdout)
	var result map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &result))
	require.Equal(t, map[string]any{"status": "success", "id": id}, result)
	server.requirePut(t)
}

func TestUpdateEntityPutBody(t *testing.T) {
	entity := testEntities[0]
	entity.DisplayName = "Custom Display Name"
	entity.InMaintenance = true
	server := newUpdateServer(t, entityJSON(t, entity))

	_, err := updateAgainst(t, server, &Options{
		ID:         entity.ID,
		Tags:       map[string]string{"team": "frontend", "new": "value", "expr": "a=b=c"},
		RemoveTags: []string{"environment"},
	})
	require.NoError(t, err)

	require.Equal(t, map[string]any{
		"displayName": "Custom Display Name",
		"tags":        map[string]any{"team": "frontend", "new": "value", "expr": "a=b=c", "environment": nil},
	}, server.requirePut(t))
}

func TestUpdateEntityNullTags(t *testing.T) {
	server := newUpdateServer(t, `{"id":"e-1","type":"Service","tags":null}`)

	stdout, err := updateAgainst(t, server, &Options{ID: "e-1", Tags: map[string]string{"k": "v"}, RemoveTags: []string{"gone"}})
	require.NoError(t, err)
	require.Contains(t, stdout, "updated successfully")
	require.Equal(t, map[string]any{"tags": map[string]any{"k": "v", "gone": nil}}, server.requirePut(t))
}

// Reads can be stale, so requested changes are sent even when the GET shows them applied or the key absent.
func TestUpdateEntitySendsChangesRegardlessOfCurrentTags(t *testing.T) {
	server := newUpdateServer(t, entityJSON(t, testEntities[0]))

	stdout, err := updateAgainst(t, server, &Options{
		ID:         "e-1234567890",
		Tags:       map[string]string{"team": "backend"},
		RemoveTags: []string{"absent"},
		JSON:       true,
	})
	require.NoError(t, err)
	require.JSONEq(t, `{"status":"success","id":"e-1234567890"}`, stdout)
	require.Equal(t, map[string]any{
		"displayName": "Test Host 1",
		"tags":        map[string]any{"team": "backend", "absent": nil},
	}, server.requirePut(t))
}

func TestUpdateEntityRejectsUnexpectedGetBody(t *testing.T) {
	tests := map[string]string{
		"empty object":   `{}`,
		"null":           `null`,
		"wrapped entity": `{"entity":{"id":"e-1","type":"Service"}}`,
		"different id":   `{"id":"e-2","type":"Service"}`,
		"missing type":   `{"id":"e-1"}`,
		"empty type":     `{"id":"e-1","type":""}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			server := newUpdateServer(t, body)
			_, err := updateAgainst(t, server, &Options{ID: "e-1", Tags: map[string]string{"a": "b"}})
			require.ErrorIs(t, err, ErrUnexpectedEntity)
			require.Equal(t, 0, server.putCount())
		})
	}
}

func TestPrintEntityStableOrder(t *testing.T) {
	tags := map[string]*string{"mid": nil}
	attributes := map[string]interface{}{}
	var wantTags, wantList, wantAttrs strings.Builder
	keys := []string{"k00", "k01", "k02", "k03", "k04", "k05", "k06", "k07", "k08", "k09", "k10", "k11", "mid"}
	for i, key := range keys {
		value := ""
		if key != "mid" {
			value = key + "v"
			tags[key] = stringPtr(value)
		}
		attributes[key] = i
		wantTags.WriteString("  " + key + ": " + value + "\n")
		wantAttrs.WriteString("  " + key + ": " + strconv.Itoa(i) + "\n")
		if i > 0 {
			wantList.WriteString(", ")
		}
		wantList.WriteString(key + "=" + value)
	}
	entity := Entity{ID: "e-1", Type: "Service", Tags: tags, Attributes: attributes}

	for range 20 {
		client, err := NewClient(&Options{})
		require.NoError(t, err)
		client.output = newOutputFile(t)
		require.NoError(t, client.printEntity(&entity))
		output := readOutputFile(t, client.output)
		require.Contains(t, output, "Tags:\n"+wantTags.String())
		require.Contains(t, output, "Attributes:\n"+wantAttrs.String())

		client.output = newOutputFile(t)
		require.NoError(t, client.printEntities([]Entity{entity}))
		require.Contains(t, readOutputFile(t, client.output), "Tags: "+wantList.String()+"\n")
	}
}
