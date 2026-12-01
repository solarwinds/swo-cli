package entities

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v2"

	"github.com/solarwinds/swo-cli/v2/config"
)

func TestNewOptions(t *testing.T) {
	opts := NewOptions()
	require.NotNil(t, opts)
	require.NotNil(t, opts.Tags)
	require.Empty(t, opts.Tags)
}

func TestValidation(t *testing.T) {
	t.Run("ValidateForGet", func(t *testing.T) {
		tests := []struct {
			name        string
			id          string
			expectError bool
		}{
			{"valid ID", "e-1234567890", false},
			{"empty ID", "", true},
			{"whitespace ID", "   ", true},
			{"tab and space ID", "\t  \n", true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				opts := NewOptions()
				opts.ID = tt.id
				err := opts.ValidateForGet()
				if tt.expectError {
					require.Error(t, err)
					require.Equal(t, errMissingEntityID, err)
				} else {
					require.NoError(t, err)
				}
			})
		}
	})

	t.Run("ValidateForList", func(t *testing.T) {
		tests := []struct {
			name        string
			entityType  string
			expectError bool
		}{
			{"valid type", "Service", false},
			{"empty type", "", true},
			{"whitespace type", "   ", true},
			{"tab and space type", "\t  \n", true},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				opts := NewOptions()
				opts.Type = tt.entityType
				err := opts.ValidateForList()
				if tt.expectError {
					require.Error(t, err)
					require.Equal(t, errMissingEntityType, err)
				} else {
					require.NoError(t, err)
				}
			})
		}
	})

	t.Run("ValidateForUpdate", func(t *testing.T) {
		tests := []struct {
			name        string
			id          string
			tags        map[string]string
			expectError bool
			expectedErr error
		}{
			{
				name:        "valid update",
				id:          "e-1234567890",
				tags:        map[string]string{"env": "production"},
				expectError: false,
			},
			{
				name:        "empty ID",
				id:          "",
				tags:        map[string]string{"env": "production"},
				expectError: true,
				expectedErr: errMissingEntityID,
			},
			{
				name:        "whitespace ID",
				id:          "   ",
				tags:        map[string]string{"env": "production"},
				expectError: true,
				expectedErr: errMissingEntityID,
			},
			{
				name:        "no tags",
				id:          "e-1234567890",
				tags:        map[string]string{},
				expectError: true,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				opts := NewOptions()
				opts.ID = tt.id
				opts.Tags = tt.tags
				err := opts.ValidateForUpdate()
				if tt.expectError {
					require.Error(t, err)
					if tt.expectedErr != nil {
						require.Equal(t, tt.expectedErr, err)
					}
				} else {
					require.NoError(t, err)
				}
			})
		}
	})
}

func TestParseTagsEdgeCases(t *testing.T) {
	tests := []struct {
		name        string
		tagStrings  []string
		expected    map[string]string
		expectError bool
	}{
		{
			name:        "empty slice",
			tagStrings:  []string{},
			expected:    map[string]string{},
			expectError: false,
		},
		{
			name:       "multiple equals signs",
			tagStrings: []string{"config=app=test=value"},
			expected: map[string]string{
				"config": "app=test=value",
			},
			expectError: false,
		},
		{
			name:        "missing equals",
			tagStrings:  []string{"invalid"},
			expectError: true,
		},
		{
			name:        "multiple invalid tags",
			tagStrings:  []string{"valid=ok", "invalid", "also=good"},
			expectError: true,
		},
		{
			name:       "unicode characters",
			tagStrings: []string{"环境=生产", "tëam=bäckend"},
			expected: map[string]string{
				"环境":   "生产",
				"tëam": "bäckend",
			},
			expectError: false,
		},
		{
			name:       "special characters",
			tagStrings: []string{"host-name=web-server.example.com", "port=8080"},
			expected: map[string]string{
				"host-name": "web-server.example.com",
				"port":      "8080",
			},
			expectError: false,
		},
		{
			name:       "value with commas",
			tagStrings: []string{"owners=alice,bob"},
			expected:   map[string]string{"owners": "alice,bob"},
		},
		{
			name:       "same key with same value",
			tagStrings: []string{"env=prod", "env= prod"},
			expected:   map[string]string{"env": "prod"},
		},
		{
			name:        "same key with different values",
			tagStrings:  []string{"env=prod", "env=staging"},
			expectError: true,
		},
		{
			name:        "only whitespace key",
			tagStrings:  []string{"  =value"},
			expectError: true,
		},
		{
			name: "very long key and value",
			tagStrings: []string{
				"very-long-key-with-many-characters-that-should-still-work=very-long-value-with-many-characters-that-should-also-work-without-any-issues",
			},
			expected: map[string]string{
				"very-long-key-with-many-characters-that-should-still-work": "very-long-value-with-many-characters-that-should-also-work-without-any-issues",
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := NewOptions()
			err := opts.ParseTags(tt.tagStrings)

			if tt.expectError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.expected, opts.Tags)
			}
		})
	}
}

func TestValidateForUpdateRemoveTags(t *testing.T) {
	tests := []struct {
		name       string
		tags       map[string]string
		removeTags []string
		wantErr    error
	}{
		{"remove only", map[string]string{}, []string{"env"}, nil},
		{"set and remove different keys", map[string]string{"a": "b"}, []string{"env"}, nil},
		{"nothing to do", map[string]string{}, nil, errAtLeastOneTag},
		{"empty remove key", map[string]string{}, []string{" "}, errEmptyRemoveTag},
		{"same key set and removed", map[string]string{"env": "x"}, []string{"env"}, errTagSetAndRemoved},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := NewOptions()
			opts.ID = "e-1"
			opts.Tags = tt.tags
			opts.RemoveTags = tt.removeTags
			err := opts.ValidateForUpdate()
			if tt.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

func TestUpdateCommandFlagsHaveUniqueNames(t *testing.T) {
	for _, sub := range NewEntitiesCommand().Subcommands {
		if sub.Name != "update" {
			continue
		}
		for _, flag := range sub.Flags {
			names := flag.Names()
			seen := make(map[string]struct{}, len(names))
			for _, n := range names {
				seen[n] = struct{}{}
			}
			require.Len(t, seen, len(names), "duplicate names in flag %v", names)
		}
		return
	}
	t.Fatal("update subcommand not found")
}

func TestParseRemoveTags(t *testing.T) {
	opts := NewOptions()
	require.NoError(t, opts.ParseRemoveTags([]string{" env ", "env", "team", "\tteam"}))
	require.Equal(t, []string{"env", "team"}, opts.RemoveTags)

	require.ErrorIs(t, opts.ParseRemoveTags([]string{"a,b"}), errCommaInRemoveTag)
	require.ErrorIs(t, opts.ParseRemoveTags([]string{"  "}), errEmptyRemoveTag)

	opts = NewOptions()
	opts.ID = "e-1"
	require.NoError(t, opts.ParseTags([]string{"env=prod"}))
	require.NoError(t, opts.ParseRemoveTags([]string{" env "}))
	require.ErrorIs(t, opts.ValidateForUpdate(), errTagSetAndRemoved)
}

func TestUpdateCommandRemoveTagIsNotSplitOnCommas(t *testing.T) {
	app := &cli.App{Commands: []*cli.Command{NewEntitiesCommand()}}
	err := app.Run([]string{"swo", "entities", "update", "--id", "e-1", "--remove-tag", "a,b"})
	require.ErrorIs(t, err, errCommaInRemoveTag)
}

func TestUpdateCommandTrimsIDAndKeepsCommasInTagValues(t *testing.T) {
	server := newUpdateServer(t, `{"id":"e-1","type":"Service","tags":{"env":"prod"}}`)
	app := &cli.App{
		Flags: []cli.Flag{
			&cli.StringFlag{Name: config.APIURLContextKey, Value: server.URL},
			&cli.StringFlag{Name: config.TokenContextKey, Value: "test-token"},
		},
		Commands: []*cli.Command{NewEntitiesCommand()},
	}

	err := app.Run([]string{"swo", "entities", "update", "--id", " e-1 ", "--tag", "owners=alice,bob", "-t", "team=x"})
	require.NoError(t, err)
	require.Equal(t, map[string]any{"owners": "alice,bob", "team": "x"}, server.requirePut(t)["tags"])
}
