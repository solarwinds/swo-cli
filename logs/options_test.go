package logs

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewOptions(t *testing.T) {
	fixedTime, err := time.Parse(time.DateTime, "2000-01-01 10:00:30")
	require.NoError(t, err)

	testCases := []struct {
		name          string
		action        func()
		opts          *Options
		expected      Options
		expectedError error
	}{
		{
			name: "parse human readable min time",
			opts: &Options{minTime: "5 seconds ago"},
			expected: Options{
				args:    []string{},
				minTime: inLocal(fixedTime.Add(-5 * time.Second)),
			},
			action: func() {
				now = fixedTime
			},
		},
		{
			name: "parse human readable max time",
			opts: &Options{maxTime: "in 5 seconds"},
			expected: Options{
				args:    []string{},
				maxTime: inLocal(fixedTime.Add(5 * time.Second)),
			},
			action: func() {
				now = fixedTime
			},
		},
		{
			name: "fail parsing min time",
			opts: &Options{minTime: "what?"},
			action: func() {
				now = fixedTime
			},
			expectedError: errMinTimeFlag,
		},
	}

	origNow := now
	t.Cleanup(func() { now = origNow })

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.action != nil {
				tc.action()
			}

			err := tc.opts.Init([]string{})
			require.True(t, errors.Is(err, tc.expectedError), "error: %v, expected: %v", err, tc.expectedError)
			if tc.expectedError != nil {
				return
			}

			require.Equal(t, &tc.expected, tc.opts)
		})
	}
}

func TestParseTime(t *testing.T) {
	fixedTime, err := time.Parse(time.DateTime, "2000-01-01 10:00:30")
	require.NoError(t, err)

	now = fixedTime

	testCases := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "RFC3339",
			input:    "2000-01-01T12:13:14Z",
			expected: inLocal(time.Date(2000, 1, 1, 12, 13, 14, 0, time.UTC)),
		},
		{
			name:     "RFC3339 keeps fractional seconds",
			input:    "2000-01-01T12:13:14.123456789Z",
			expected: inLocal(time.Date(2000, 1, 1, 12, 13, 14, 123456789, time.UTC)),
		},
		{
			name:     "no zone means local time",
			input:    "2000-01-01 12:13:14",
			expected: inLocal(time.Date(2000, 1, 1, 12, 13, 14, 0, time.Local)),
		},
		{
			name:     "ISO with T and no zone means local time",
			input:    "2000-01-01T12:13:14",
			expected: inLocal(time.Date(2000, 1, 1, 12, 13, 14, 0, time.Local)),
		},
		{
			name:     "ISO with T, fractional seconds and no zone",
			input:    "2000-01-01T12:13:14.123456789",
			expected: inLocal(time.Date(2000, 1, 1, 12, 13, 14, 123456789, time.Local)),
		},
		{
			name:     "no zone with fractional seconds",
			input:    "2000-01-01 12:13:14.5",
			expected: inLocal(time.Date(2000, 1, 1, 12, 13, 14, 500000000, time.Local)),
		},
		{
			name:     "RFC822Z",
			input:    "04 Feb 00 13:14 +0000",
			expected: inLocal(time.Date(2000, 2, 4, 13, 14, 0, 0, time.UTC)),
		},
		{
			name:     "human readable",
			input:    "5 seconds ago",
			expected: inLocal(fixedTime.Add(-5 * time.Second)),
		},
		{
			name:     "date only means local midnight",
			input:    "2026-12-03",
			expected: inLocal(time.Date(2026, 12, 3, 0, 0, 0, 0, time.Local)),
		},
		{
			name:     "date only with UTC means UTC midnight",
			input:    "2026-12-03 UTC",
			expected: "2026-12-03T00:00:00Z",
		},
		{
			name:     "append UTC at the end",
			input:    "2024-05-13 13:00:00 UTC",
			expected: "2024-05-13T13:00:00Z",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := parseTime(tc.input)
			require.NoError(t, err)

			require.Equal(t, tc.expected, result)
		})
	}
}

// inLocal formats t as parseTime does: RFC3339Nano in the machine's local zone.
func inLocal(t time.Time) string {
	return t.In(time.Local).Format(time.RFC3339Nano)
}

func TestInitRejectsFollowWithMaxTime(t *testing.T) {
	opts := &Options{follow: true, maxTime: "2000-01-01T12:13:14Z"}

	err := opts.Init(nil)
	require.ErrorIs(t, err, errFollowWithMaxTime)
	require.Contains(t, err.Error(), "--follow cannot be combined with --max-time")
}

func TestInitValidatesLimit(t *testing.T) {
	testCases := []struct {
		name    string
		opts    Options
		wantErr error
	}{
		{name: "positive", opts: Options{limit: 1, limitSet: true}},
		{name: "zero", opts: Options{limit: 0, limitSet: true}, wantErr: errInvalidLimit},
		{name: "negative", opts: Options{limit: -1, limitSet: true}, wantErr: errInvalidLimit},
		{name: "with follow", opts: Options{limit: 10, limitSet: true, follow: true}, wantErr: errFollowWithLimit},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.opts.Init(nil)
			if tc.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestInitFollowSetsMaxTime(t *testing.T) {
	opts := &Options{follow: true}

	require.NoError(t, opts.Init(nil))
	require.NotEmpty(t, opts.maxTime)
}

func TestInitRejectsQuoteInSystem(t *testing.T) {
	opts := &Options{system: `a" OR "b`}

	require.ErrorIs(t, opts.Init(nil), errSystemQuote)
}
