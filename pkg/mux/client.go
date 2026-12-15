// Package mux is the core.VideoHost of Mux Video (REST, HTTP basic auth with an access token).
package mux

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"9itchi-account-api/core"
)

const apiBase = "https://api.mux.com"

// Client calls the Mux API. BaseURL is only changed by tests.
type Client struct {
	BaseURL     string
	tokenID     string
	tokenSecret string
	http        *http.Client
}

func New(tokenID, tokenSecret string) *Client {
	return &Client{BaseURL: apiBase, tokenID: tokenID, tokenSecret: tokenSecret, http: &http.Client{Timeout: 10 * time.Second}}
}

type upload struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Status  string `json:"status"`
	AssetID string `json:"asset_id"`
}

func (u upload) core() core.VideoUpload {
	return core.VideoUpload{ID: u.ID, URL: u.URL, Status: u.Status, AssetID: u.AssetID}
}

func (c *Client) CreateUpload(ctx context.Context, corsOrigin string) (core.VideoUpload, error) {
	var out upload
	err := c.call(ctx, http.MethodPost, "/video/v1/uploads", map[string]any{
		"cors_origin":        corsOrigin,
		"new_asset_settings": map[string]any{"playback_policies": []string{"public"}, "video_quality": "basic"},
	}, &out)
	return out.core(), err
}

func (c *Client) GetUpload(ctx context.Context, id string) (core.VideoUpload, error) {
	var out upload
	err := c.call(ctx, http.MethodGet, "/video/v1/uploads/"+url.PathEscape(id), nil, &out)
	return out.core(), err
}

func (c *Client) GetAsset(ctx context.Context, id string) (core.VideoAsset, error) {
	var out struct {
		Status      string  `json:"status"`
		Duration    float64 `json:"duration"`
		PlaybackIDs []struct {
			ID     string `json:"id"`
			Policy string `json:"policy"`
		} `json:"playback_ids"`
	}
	if err := c.call(ctx, http.MethodGet, "/video/v1/assets/"+url.PathEscape(id), nil, &out); err != nil {
		return core.VideoAsset{}, err
	}
	asset := core.VideoAsset{Status: out.Status, Duration: out.Duration}
	for _, p := range out.PlaybackIDs {
		if p.Policy == "public" {
			asset.PlaybackID = p.ID
			break
		}
	}
	return asset, nil
}

// call sends one request and decodes the "data" of the answer. Errors name the status only, never the credentials.
func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.tokenID, c.tokenSecret)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("mux %s %s: %w", method, path, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("mux %s %s: status %d", method, path, res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(&struct {
		Data any `json:"data"`
	}{Data: out})
}
