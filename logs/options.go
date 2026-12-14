package logs

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/olebedev/when"

	"github.com/solarwinds/swo-cli/v2/shared"
)

var (
	now = time.Now()

	errMinTimeFlag       = errors.New("failed to parse --min-time flag")
	errMaxTimeFlag       = errors.New("failed to parse --max-time flag")
	errFollowWithMaxTime = errors.New("--follow cannot be combined with --max-time")
	errSystemQuote       = errors.New(`--system must not contain a double quote (")`)
	errFollowWithLimit   = errors.New("--follow cannot be combined with --limit")
	errInvalidLimit      = errors.New("--limit must be a positive number")

	timeLayouts = []string{
		time.Layout,
		time.ANSIC,
		time.UnixDate,
		time.RubyDate,
		time.RFC822,
		time.RFC822Z,
		time.RFC850,
		time.RFC1123,
		time.RFC1123Z,
		time.RFC3339,
		time.RFC3339Nano,
		time.Kitchen,
		time.Stamp,
		time.StampMilli,
		time.StampNano,
		time.DateTime,
		"2006-01-02T15:04:05", // also accepts fractional seconds
		time.DateOnly,
		time.TimeOnly,
		"2006-01-02 15:04:05",
	}
)

// Options represents the command line options for the logs command
type Options struct {
	shared.BaseOptions // Embedded base options (Verbose, Token, APIURL)
	args               []string
	configFile         string
	group              string
	system             string
	maxTime            string
	minTime            string
	entityID           string
	limit              int
	limitSet           bool
	json               bool
	follow             bool
}

// Init initializes the options by parsing and validating the time flags
func (opts *Options) Init(args []string) error {
	opts.args = args

	if opts.follow && opts.maxTime != "" {
		return errFollowWithMaxTime
	}

	if opts.limitSet {
		if opts.limit < 1 {
			return errInvalidLimit
		}
		if opts.follow {
			return errFollowWithLimit
		}
	}

	// --system is wrapped in quotes in the filter, so a quote would change the query.
	if strings.Contains(opts.system, `"`) {
		return errSystemQuote
	}

	if opts.minTime != "" {
		result, err := parseTime(opts.minTime)
		if err != nil {
			return errors.Join(errMinTimeFlag, err)
		}

		opts.minTime = result
	}

	if opts.follow { // set maxTime to <now - 10s> when 'follow' flag is set, it is used only for the first request
		result, err := parseTime(time.Now().Add(-10 * time.Second).Format(time.RFC3339))
		if err != nil {
			return errors.Join(errMaxTimeFlag, err)
		}

		opts.maxTime = result
	}

	if opts.maxTime != "" {
		result, err := parseTime(opts.maxTime)
		if err != nil {
			return errors.Join(errMaxTimeFlag, err)
		}

		opts.maxTime = result
	}

	return nil
}

// searchParams returns the query parameters that select which logs a request covers.
// The logs and velocity endpoints share them, so counts match the logs that `logs get` returns.
func (opts *Options) searchParams() url.Values {
	params := url.Values{}
	if opts.group != "" {
		params.Add("group", opts.group)
	}
	if opts.entityID != "" {
		params.Add("entityId", opts.entityID)
	}
	if opts.minTime != "" {
		params.Add("startTime", opts.minTime)
	}
	if opts.maxTime != "" {
		params.Add("endTime", opts.maxTime)
	}
	if filter := opts.filter(); filter != "" {
		params.Add("filter", filter)
	}
	return params
}

// filter combines the --system flag and the positional query into the API filter expression.
func (opts *Options) filter() string {
	var parts []string
	if opts.system != "" {
		parts = append(parts, `host:"`+opts.system+`"`)
	}
	if len(opts.args) != 0 {
		parts = append(parts, strings.Join(opts.args, " "))
	}
	return strings.Join(parts, " ")
}

func parseTime(input string) (string, error) {
	location := time.Local
	if strings.HasSuffix(input, " UTC") {
		l, err := time.LoadLocation("UTC")
		if err != nil {
			return "", err
		}

		location = l

		input = strings.ReplaceAll(input, " UTC", "")
	}

	for _, layout := range timeLayouts {
		// Times without a zone are in location; times with a zone or offset keep it.
		result, err := time.ParseInLocation(layout, input, location)
		if err == nil {
			result = result.In(location)
			return result.Format(time.RFC3339Nano), nil
		}
	}

	result, err := when.EN.Parse(input, now)
	if err != nil {
		return "", err
	}
	if result == nil {
		return "", ErrInvalidDateTime
	}

	return result.Time.In(location).Format(time.RFC3339), nil
}
