package mux

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func server(t *testing.T, h http.HandlerFunc) *Client {
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	c := New("id", "secret")
	c.BaseURL = s.URL
	return c
}

func TestCreateUploadAsksForAPublicVideo(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		assert.Equal(t, "id:secret", user+":"+pass)
		assert.Equal(t, "POST /video/v1/uploads", r.Method+" "+r.URL.Path)
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{"cors_origin":"https://exemple.tn","new_asset_settings":{"playback_policies":["public"],"video_quality":"basic"}}`, string(body))
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":"u1","url":"https://upload.example/u1","status":"waiting"}}`))
	})
	up, err := c.CreateUpload(context.Background(), "https://exemple.tn")
	require.NoError(t, err)
	assert.Equal(t, "u1", up.ID)
	assert.Equal(t, "https://upload.example/u1", up.URL)
}

func TestGetAssetKeepsThePublicPlaybackID(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/video/v1/assets/a1", r.URL.Path)
		_, _ = w.Write([]byte(`{"data":{"status":"ready","duration":35.8,"playback_ids":[{"id":"s","policy":"signed"},{"id":"p","policy":"public"}]}}`))
	})
	a, err := c.GetAsset(context.Background(), "a1")
	require.NoError(t, err)
	assert.Equal(t, "p", a.PlaybackID)
	assert.Equal(t, 35.8, a.Duration)
}

func TestARefusalIsAnError(t *testing.T) {
	c := server(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	_, err := c.GetUpload(context.Background(), "u1")
	require.ErrorContains(t, err, "status 401")
	assert.NotContains(t, err.Error(), "secret")
}
