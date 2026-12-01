package entities

import (
	"errors"
	"fmt"
	"strings"

	"github.com/solarwinds/swo-cli/v2/shared"
)

var (
	errMissingEntityID   = errors.New("entity ID is required")
	errMissingEntityType = errors.New("entity type is required")
	errInvalidTag        = errors.New("invalid tag format, expected key=value")
	errDuplicateTag      = errors.New("tag set more than once with different values")
	errAtLeastOneTag     = errors.New("at least one --tag or --remove-tag is required for update")
	errTagSetAndRemoved  = errors.New("tag cannot be both set and removed")
	errEmptyRemoveTag    = errors.New("--remove-tag key cannot be empty")
	errCommaInRemoveTag  = errors.New("--remove-tag takes a single key without commas; repeat the flag to remove several tags")
)

// Options represents the command line options for the entities command
type Options struct {
	shared.BaseOptions // Embedded base options (Verbose, Token, APIURL)
	ID                 string
	Type               string
	Name               string
	Tags               map[string]string
	RemoveTags         []string
	JSON               bool
}

// NewOptions creates a new Options instance
func NewOptions() *Options {
	return &Options{
		Tags: make(map[string]string),
	}
}

// ParseTags parses tag strings in key=value format into a map
func (o *Options) ParseTags(tagStrings []string) error {
	o.Tags = make(map[string]string)
	for _, tagStr := range tagStrings {
		parts := strings.SplitN(tagStr, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("%w: %s", errInvalidTag, tagStr)
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		if key == "" {
			return fmt.Errorf("%w: empty key in %s", errInvalidTag, tagStr)
		}
		if old, ok := o.Tags[key]; ok && old != value {
			return fmt.Errorf("%w: %s", errDuplicateTag, key)
		}
		o.Tags[key] = value
	}
	return nil
}

// ParseRemoveTags trims and dedupes tag keys to remove
func (o *Options) ParseRemoveTags(keys []string) error {
	o.RemoveTags = nil
	seen := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			return errEmptyRemoveTag
		}
		if strings.Contains(key, ",") {
			return fmt.Errorf("%w: %s", errCommaInRemoveTag, key)
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		o.RemoveTags = append(o.RemoveTags, key)
	}
	return nil
}

// ValidateForGet validates the options for get operations
func (o *Options) ValidateForGet() error {
	if strings.TrimSpace(o.ID) == "" {
		return errMissingEntityID
	}
	return nil
}

// ValidateForList validates options for list operation
func (o *Options) ValidateForList() error {
	if strings.TrimSpace(o.Type) == "" {
		return errMissingEntityType
	}
	return nil
}

// ValidateForUpdate validates options for update operation
func (o *Options) ValidateForUpdate() error {
	if strings.TrimSpace(o.ID) == "" {
		return errMissingEntityID
	}
	if len(o.Tags) == 0 && len(o.RemoveTags) == 0 {
		return errAtLeastOneTag
	}
	for _, key := range o.RemoveTags {
		if strings.TrimSpace(key) == "" {
			return errEmptyRemoveTag
		}
		if _, ok := o.Tags[key]; ok {
			return fmt.Errorf("%w: %s", errTagSetAndRemoved, key)
		}
	}
	return nil
}
