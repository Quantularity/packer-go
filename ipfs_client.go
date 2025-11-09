package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// IPFS API endpoints
	ipfsAddEndpoint = "/api/v0/add?pin=true"
	ipfsCatEndpoint = "/api/v0/cat"

	// HTTP defaults
	httpTimeout          = 30 * time.Second
	maxErrorResponseSize = 4 << 10 // 4 KB

	// URL schemes
	httpScheme  = "http://"
	httpsScheme = "https://"
)

var (
	// Error messages
	errEmptyIPFSURL  = errors.New("ipfs api url is empty")
	errEmptyPayload  = errors.New("empty payload")
	errEmptyCIDParam = errors.New("cid is empty")
	errMissingHash   = errors.New("ipfs add response missing hash")
)

// IPFSStorage defines the interface for IPFS operations
type IPFSStorage interface {
	Add(ctx context.Context, fileName string, data []byte) (string, error)
	Cat(ctx context.Context, cid string) ([]byte, error)
}

// httpIPFSClient implements IPFSStorage using HTTP API
type httpIPFSClient struct {
	baseURL    string
	httpClient *http.Client
}

// newIPFSClient creates a new IPFS HTTP client
func newIPFSClient(apiURL string) (*httpIPFSClient, error) {
	if apiURL == "" {
		return nil, errEmptyIPFSURL
	}

	normalized := normalizeURL(apiURL)

	return &httpIPFSClient{
		baseURL: normalized,
		httpClient: &http.Client{
			Timeout: httpTimeout,
		},
	}, nil
}

// normalizeURL ensures the URL has a proper HTTP scheme
func normalizeURL(apiURL string) string {
	if strings.HasPrefix(apiURL, httpScheme) || strings.HasPrefix(apiURL, httpsScheme) {
		return apiURL
	}
	return httpScheme + apiURL
}

// Add uploads data to IPFS and returns the CID
func (c *httpIPFSClient) Add(ctx context.Context, fileName string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", errEmptyPayload
	}

	body, contentType, err := c.createMultipartBody(fileName, data)
	if err != nil {
		return "", err
	}

	req, err := c.createRequest(ctx, http.MethodPost, ipfsAddEndpoint, body)
	if err != nil {
		return "", fmt.Errorf("create add request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ipfs add request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", c.handleErrorResponse(resp, "add")
	}

	return c.parseAddResponse(resp.Body)
}

// createMultipartBody creates a multipart form with the file data
func (c *httpIPFSClient) createMultipartBody(fileName string, data []byte) (*bytes.Buffer, string, error) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	part, err := writer.CreateFormFile("file", fileName)
	if err != nil {
		return nil, "", fmt.Errorf("create multipart form file: %w", err)
	}

	if _, err = part.Write(data); err != nil {
		return nil, "", fmt.Errorf("write data to multipart form: %w", err)
	}

	if err = writer.Close(); err != nil {
		return nil, "", fmt.Errorf("close multipart writer: %w", err)
	}

	return body, writer.FormDataContentType(), nil
}

// createRequest creates an HTTP request with the given parameters
func (c *httpIPFSClient) createRequest(ctx context.Context, method, endpoint string, body io.Reader) (*http.Request, error) {
	url := c.baseURL + endpoint
	return http.NewRequestWithContext(ctx, method, url, body)
}

// handleErrorResponse creates an error from a non-OK HTTP response
func (c *httpIPFSClient) handleErrorResponse(resp *http.Response, operation string) error {
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorResponseSize))
	return fmt.Errorf("ipfs %s request returned %s: %s", operation, resp.Status, string(respBytes))
}

// parseAddResponse extracts the CID from the IPFS add response
func (c *httpIPFSClient) parseAddResponse(body io.Reader) (string, error) {
	var parsed struct {
		Hash string `json:"Hash"`
	}
	if err := json.NewDecoder(body).Decode(&parsed); err != nil {
		return "", fmt.Errorf("decode ipfs response: %w", err)
	}
	if parsed.Hash == "" {
		return "", errMissingHash
	}
	return parsed.Hash, nil
}

// Cat retrieves data from IPFS by CID
func (c *httpIPFSClient) Cat(ctx context.Context, cid string) ([]byte, error) {
	if cid == "" {
		return nil, errEmptyCIDParam
	}

	endpoint := c.buildCatEndpoint(cid)
	req, err := c.createRequest(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create cat request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ipfs cat request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, c.handleErrorResponse(resp, "cat")
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read ipfs cat response: %w", err)
	}
	return data, nil
}

// buildCatEndpoint constructs the IPFS cat endpoint with the CID parameter
func (c *httpIPFSClient) buildCatEndpoint(cid string) string {
	return ipfsCatEndpoint + "?arg=" + url.QueryEscape(cid)
}

// BaseURL returns the IPFS API base URL
func (c *httpIPFSClient) BaseURL() string {
	return c.baseURL
}
