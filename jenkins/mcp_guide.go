package jenkins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	jenkins "github.com/bndr/gojenkins"
)

// mcpGuidesBase is the root of the jenkins-mcp plugin's guide REST API.
const mcpGuidesBase = "/mcp-guides"

// mcpGuideOriginBundled is the origin of a guide that ships with the plugin and
// has no override in Jenkins.
const mcpGuideOriginBundled = "bundled"

// errMCPGuidesUnavailable means Jenkins does not serve the guide REST API,
// usually because the jenkins-mcp plugin is not installed.
var errMCPGuidesUnavailable = errors.New("no MCP guide API at " + mcpGuidesBase + "; is the jenkins-mcp plugin installed in Jenkins?")

// mcpGuideNamePattern is the plugin's rule for guide names.
var mcpGuideNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// mcpGuide is a usage guide as GET /mcp-guides/<name>/json returns it.
type mcpGuide struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Order       int64  `json:"order"`
	Origin      string `json:"origin"`
	URI         string `json:"uri"`
	Content     string `json:"content"`
}

// mcpGuideInput is the body of PUT /mcp-guides/<name>/json. A nil field keeps
// the guide's current value, or the plugin's default for a new guide.
type mcpGuideInput struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Order       *int64  `json:"order,omitempty"`
	Content     string  `json:"content"`
}

// mcpGuideError is the error body of the guide REST API.
type mcpGuideError struct {
	Error string `json:"error"`
}

// GetMCPGuide returns the guide with the given name, or nil when Jenkins has
// none. A bundled guide is returned with its origin; the caller decides what
// it means.
func (j *jenkinsAdapter) GetMCPGuide(ctx context.Context, name string) (*mcpGuide, error) {
	status, body, err := j.mcpGuideRequest(ctx, http.MethodGet, name, nil)
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusOK:
		var guide mcpGuide
		if err := json.Unmarshal(body, &guide); err != nil {
			return nil, fmt.Errorf("could not parse MCP guide %q: %w", name, err)
		}
		return &guide, nil
	case status == http.StatusNotFound && mcpGuideErrorMessage(body) != "":
		return nil, nil
	case status == http.StatusNotFound:
		return nil, errMCPGuidesUnavailable
	default:
		return nil, mcpGuideStatusError(http.MethodGet, name, status, body)
	}
}

// PutMCPGuide creates or replaces a guide. A guide of the same name that ships
// with the plugin stays available and comes back when the guide is deleted.
func (j *jenkinsAdapter) PutMCPGuide(ctx context.Context, name string, guide mcpGuideInput) error {
	payload, err := json.Marshal(guide)
	if err != nil {
		return err
	}
	status, body, err := j.mcpGuideRequest(ctx, http.MethodPut, name, payload)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return mcpGuideStatusError(http.MethodPut, name, status, body)
	}
	return nil
}

// DeleteMCPGuide deletes a guide added in Jenkins, which restores the bundled
// guide of the same name if there is one. A guide that is already gone is not
// an error.
func (j *jenkinsAdapter) DeleteMCPGuide(ctx context.Context, name string) error {
	status, body, err := j.mcpGuideRequest(ctx, http.MethodDelete, name, nil)
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusNotFound && mcpGuideErrorMessage(body) != "":
		return nil
	default:
		return mcpGuideStatusError(http.MethodDelete, name, status, body)
	}
}

// mcpGuideRequest sends one request to /mcp-guides/<name>/json and returns its
// status and body. The plugin accepts changes only with Basic authentication,
// which the provider's username and password or API token supply.
func (j *jenkinsAdapter) mcpGuideRequest(ctx context.Context, method, name string, payload []byte) (int, []byte, error) {
	if !mcpGuideNamePattern.MatchString(name) {
		return 0, nil, fmt.Errorf("invalid MCP guide name %q", name)
	}
	r, ok := j.Requester.(*jenkins.Requester)
	if !ok {
		return 0, nil, fmt.Errorf("unexpected requester type %T", j.Requester)
	}

	endpoint := strings.TrimRight(r.Base, "/") + mcpGuidesBase + "/" + url.PathEscape(name) + "/json"
	var reader io.Reader
	if payload != nil {
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	if r.BasicAuth != nil {
		req.SetBasicAuth(r.BasicAuth.Username, r.BasicAuth.Password)
	}

	resp, err := r.Client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}

// mcpGuideErrorMessage returns the error message of a guide API error body,
// or "" when the body is not one. Jenkins' own 404 page has no message.
func mcpGuideErrorMessage(body []byte) string {
	var e mcpGuideError
	if err := json.Unmarshal(body, &e); err != nil {
		return ""
	}
	return e.Error
}

func mcpGuideStatusError(method, name string, status int, body []byte) error {
	message := mcpGuideErrorMessage(body)
	if message == "" {
		message = strings.TrimSpace(string(body))
		if len(message) > maxErrorBodyExcerpt {
			message = message[:maxErrorBodyExcerpt]
		}
	}
	if message == "" {
		message = "(empty response body)"
	}
	return &statusError{
		StatusCode: status,
		Attempts:   1,
		Method:     method,
		URL:        mcpGuidesBase + "/" + name + "/json",
		Body:       message,
	}
}
