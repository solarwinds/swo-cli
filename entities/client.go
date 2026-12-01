// Package entities provides a client for retrieving and managing entities from the SWO API.
package entities

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"

	"github.com/solarwinds/swo-cli/v2/shared"
)

const (
	// DefaultPageSize for retrieving list of enties etc.
	DefaultPageSize = 100
)

var (
	// ErrInvalidAPIResponse indicates a non-2xx status code was received from the API
	ErrInvalidAPIResponse = shared.ErrInvalidAPIResponse
	// ErrNoContent indicates an empty response body was received from the API
	ErrNoContent = errors.New("no content")
	// ErrUnexpectedEntity indicates the API returned an entity that does not match the requested ID
	ErrUnexpectedEntity = errors.New("unexpected entity in API response")

	errInvalidEntityID = errors.New("invalid entity ID")
)

// Client is an entities client
type Client struct {
	opts       *Options
	httpClient *http.Client
	output     *os.File
}

// Entity represents an entity from the SWO API
type Entity struct {
	ID            string                 `json:"id"`
	Type          string                 `json:"type"`
	Name          string                 `json:"name,omitempty"`
	DisplayName   string                 `json:"displayName,omitempty"`
	CreatedTime   string                 `json:"createdTime,omitempty"`
	UpdatedTime   string                 `json:"updatedTime,omitempty"`
	LastSeenTime  string                 `json:"lastSeenTime"`
	InMaintenance bool                   `json:"inMaintenance"`
	Tags          map[string]*string     `json:"tags"`
	Attributes    map[string]interface{} `json:"attributes,omitempty"`
}

// updateEntityRequest is the PUT body. The API merges tags (keys not sent are kept, a nil value removes the key) and resets an omitted displayName.
type updateEntityRequest struct {
	DisplayName string             `json:"displayName,omitempty"`
	Tags        map[string]*string `json:"tags"`
}

type updateEntityResult struct {
	Status string `json:"status"`
	ID     string `json:"id"`
}

type pageInfo struct {
	PrevPage string `json:"prevPage"`
	NextPage string `json:"nextPage"`
}

type listEntitiesResponse struct {
	Entities []Entity `json:"entities"`
	pageInfo `json:"pageInfo"`
}

type listTypesResponse struct {
	Types []string `json:"types"`
}

// NewClient creates a new entities client
func NewClient(opts *Options) (*Client, error) {
	// Configure logging based on verbose flag
	shared.SetupLogger(opts.Verbose)

	return &Client{
		httpClient: shared.NewHTTPClient(),
		opts:       opts,
		output:     os.Stdout,
	}, nil
}

func (c *Client) prepareListRequest(ctx context.Context, nextPage string) (*http.Request, error) {
	var entitiesEndpoint string
	var err error
	params := url.Values{}

	if nextPage == "" {
		entitiesEndpoint, err = url.JoinPath(c.opts.APIURL, "v1/entities")
		if err != nil {
			return nil, err
		}

		// Type is required
		params.Add("type", c.opts.Type)

		// Name is optional
		if c.opts.Name != "" {
			params.Add("name", c.opts.Name)
		}

		params.Add("pageSize", strconv.Itoa(DefaultPageSize))
	} else {
		u, err := url.Parse(nextPage)
		if err != nil {
			return nil, fmt.Errorf("failed to parse nextPage field: %w", err)
		}

		entitiesEndpoint, err = url.JoinPath(c.opts.APIURL, u.Path)
		if err != nil {
			return nil, err
		}

		params, err = url.ParseQuery(u.RawQuery)
		if err != nil {
			return nil, err
		}
	}

	entitiesURL, err := url.Parse(entitiesEndpoint)
	if err != nil {
		return nil, err
	}

	entitiesURL.RawQuery = params.Encode()

	return shared.NewRequest(ctx, http.MethodGet, entitiesURL.String(), c.opts.Token, nil)
}

// entityEndpoint returns the URL of entity c.opts.ID, escaped as a single path segment.
func (c *Client) entityEndpoint() (string, error) {
	if c.opts.ID == "." || c.opts.ID == ".." {
		return "", fmt.Errorf("%w: %q", errInvalidEntityID, c.opts.ID)
	}
	return url.JoinPath(c.opts.APIURL, "v1/entities", url.PathEscape(c.opts.ID))
}

func (c *Client) prepareGetRequest(ctx context.Context) (*http.Request, error) {
	endpoint, err := c.entityEndpoint()
	if err != nil {
		return nil, err
	}

	return shared.NewRequest(ctx, http.MethodGet, endpoint, c.opts.Token, nil)
}

// tagChanges returns the tags to send: the requested values, and nil for keys to remove.
func (c *Client) tagChanges() map[string]*string {
	changes := make(map[string]*string, len(c.opts.Tags)+len(c.opts.RemoveTags))
	for key, value := range c.opts.Tags {
		changes[key] = &value
	}
	for _, key := range c.opts.RemoveTags {
		changes[key] = nil
	}
	return changes
}

func (c *Client) prepareUpdateRequest(ctx context.Context, entity *Entity, tags map[string]*string) (*http.Request, error) {
	endpoint, err := c.entityEndpoint()
	if err != nil {
		return nil, err
	}

	jsonData, err := json.Marshal(updateEntityRequest{
		DisplayName: entity.DisplayName,
		Tags:        tags,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal entity data: %w", err)
	}

	return shared.NewRequest(ctx, http.MethodPut, endpoint, c.opts.Token, bytes.NewBuffer(jsonData))
}

func (c *Client) prepareListTypesRequest(ctx context.Context) (*http.Request, error) {
	endpoint, err := url.JoinPath(c.opts.APIURL, "v1/metadata/entities/types")
	if err != nil {
		return nil, err
	}

	return shared.NewRequest(ctx, http.MethodGet, endpoint, c.opts.Token, nil)
}

func (c *Client) doRequest(req *http.Request) ([]byte, error) {
	return shared.Do(c.httpClient, req)
}

func (c *Client) printEntities(entities []Entity) error {
	for _, entity := range entities {
		if c.opts.JSON {
			jsonData, err := json.Marshal(entity)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(c.output, string(jsonData))
		} else {
			_, _ = fmt.Fprintf(c.output, "ID: %s, Type: %s", entity.ID, entity.Type)
			if entity.Name != "" {
				_, _ = fmt.Fprintf(c.output, ", Name: %s", entity.Name)
			}
			if entity.DisplayName != "" {
				_, _ = fmt.Fprintf(c.output, ", DisplayName: %s", entity.DisplayName)
			}
			_, _ = fmt.Fprintf(c.output, ", InMaintenance: %t", entity.InMaintenance)
			if len(entity.Tags) > 0 {
				_, _ = fmt.Fprintf(c.output, ", Tags: ")
				for i, key := range sortedKeys(entity.Tags) {
					if i > 0 {
						_, _ = fmt.Fprintf(c.output, ", ")
					}
					_, _ = fmt.Fprintf(c.output, "%s=%s", key, tagValue(entity.Tags[key]))
				}
			}
			_, _ = fmt.Fprintln(c.output)
		}
	}
	return nil
}

func (c *Client) printEntity(entity *Entity) error {
	if c.opts.JSON {
		jsonData, err := json.Marshal(entity)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(c.output, string(jsonData))
	} else {
		_, _ = fmt.Fprintf(c.output, "ID: %s\n", entity.ID)
		_, _ = fmt.Fprintf(c.output, "Type: %s\n", entity.Type)
		if entity.Name != "" {
			_, _ = fmt.Fprintf(c.output, "Name: %s\n", entity.Name)
		}
		if entity.DisplayName != "" {
			_, _ = fmt.Fprintf(c.output, "DisplayName: %s\n", entity.DisplayName)
		}
		if entity.CreatedTime != "" {
			_, _ = fmt.Fprintf(c.output, "CreatedTime: %s\n", entity.CreatedTime)
		}
		if entity.UpdatedTime != "" {
			_, _ = fmt.Fprintf(c.output, "UpdatedTime: %s\n", entity.UpdatedTime)
		}
		_, _ = fmt.Fprintf(c.output, "LastSeenTime: %s\n", entity.LastSeenTime)
		_, _ = fmt.Fprintf(c.output, "InMaintenance: %t\n", entity.InMaintenance)

		if len(entity.Tags) > 0 {
			_, _ = fmt.Fprintf(c.output, "Tags:\n")
			for _, key := range sortedKeys(entity.Tags) {
				_, _ = fmt.Fprintf(c.output, "  %s: %s\n", key, tagValue(entity.Tags[key]))
			}
		}

		if len(entity.Attributes) > 0 {
			_, _ = fmt.Fprintf(c.output, "Attributes:\n")
			for _, key := range sortedKeys(entity.Attributes) {
				_, _ = fmt.Fprintf(c.output, "  %s: %v\n", key, entity.Attributes[key])
			}
		}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func tagValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (c *Client) printTypes(types []string) error {
	if c.opts.JSON {
		jsonData, err := json.Marshal(map[string][]string{"types": types})
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(c.output, string(jsonData))
	} else {
		for _, entityType := range types {
			_, _ = fmt.Fprintln(c.output, entityType)
		}
	}
	return nil
}

// ListEntities retrieves and displays entities
func (c *Client) ListEntities(ctx context.Context) error {
	var nextPage string
	seen := shared.PageGuard{}

	for {
		request, err := c.prepareListRequest(ctx, nextPage)
		if err != nil {
			return fmt.Errorf("error while preparing http request to SWO: %w", err)
		}

		content, err := c.doRequest(request)
		if err != nil {
			return err
		}

		if len(content) == 0 {
			return ErrNoContent
		}

		var response listEntitiesResponse
		err = json.Unmarshal(content, &response)
		if err != nil {
			return fmt.Errorf("error while unmarshaling http response body from SWO: %w", err)
		}

		err = c.printEntities(response.Entities)
		if err != nil {
			return fmt.Errorf("failed to print entities: %w", err)
		}

		if response.NextPage == "" {
			break
		}

		if err := seen.Check(response.NextPage); err != nil {
			return err
		}

		nextPage = response.NextPage
	}

	return nil
}

// GetEntity retrieves and displays a single entity by ID
func (c *Client) GetEntity(ctx context.Context) error {
	request, err := c.prepareGetRequest(ctx)
	if err != nil {
		return fmt.Errorf("error while preparing http request to SWO: %w", err)
	}

	content, err := c.doRequest(request)
	if err != nil {
		return err
	}

	if len(content) == 0 {
		return ErrNoContent
	}

	var entity Entity
	err = json.Unmarshal(content, &entity)
	if err != nil {
		return fmt.Errorf("error while unmarshaling http response body from SWO: %w", err)
	}

	return c.printEntity(&entity)
}

// UpdateEntity sets and removes entity tags
func (c *Client) UpdateEntity(ctx context.Context) error {
	// The GET supplies displayName, which the PUT resets to the entity name when omitted.
	getRequest, err := c.prepareGetRequest(ctx)
	if err != nil {
		return fmt.Errorf("error while preparing get request to SWO: %w", err)
	}

	content, err := c.doRequest(getRequest)
	if err != nil {
		return err
	}

	if len(content) == 0 {
		return ErrNoContent
	}

	var entity Entity
	err = json.Unmarshal(content, &entity)
	if err != nil {
		return fmt.Errorf("error while unmarshaling entity from SWO: %w", err)
	}

	if entity.ID != c.opts.ID || entity.Type == "" {
		return fmt.Errorf("%w: requested id %q, got id %q with type %q", ErrUnexpectedEntity, c.opts.ID, entity.ID, entity.Type)
	}

	updateRequest, err := c.prepareUpdateRequest(ctx, &entity, c.tagChanges())
	if err != nil {
		return fmt.Errorf("error while preparing update request to SWO: %w", err)
	}

	// Use doRequest for consistency - empty content is acceptable for updates
	_, err = c.doRequest(updateRequest)
	if err != nil {
		return err
	}

	if !c.opts.JSON {
		_, _ = fmt.Fprintf(c.output, "Entity %s updated successfully\n", c.opts.ID)
		return nil
	}
	jsonData, err := json.Marshal(updateEntityResult{Status: "success", ID: c.opts.ID})
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintln(c.output, string(jsonData))
	return nil
}

// ListTypes retrieves and displays all available entity types
func (c *Client) ListTypes(ctx context.Context) error {
	request, err := c.prepareListTypesRequest(ctx)
	if err != nil {
		return fmt.Errorf("error while preparing http request to SWO: %w", err)
	}

	content, err := c.doRequest(request)
	if err != nil {
		return err
	}

	if len(content) == 0 {
		return ErrNoContent
	}

	var response listTypesResponse
	err = json.Unmarshal(content, &response)
	if err != nil {
		return fmt.Errorf("error while unmarshaling http response body from SWO: %w", err)
	}

	return c.printTypes(response.Types)
}
