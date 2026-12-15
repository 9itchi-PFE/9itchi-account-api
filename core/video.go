package core

import "context"

// VideoUpload is a direct upload: the browser sends the file to URL. AssetID appears once the file arrived.
// Status is waiting, asset_created, errored, cancelled or timed_out.
type VideoUpload struct {
	ID      string
	URL     string
	Status  string
	AssetID string
}

// VideoAsset is a video at the host. Status is preparing, ready or errored; Duration is in seconds.
type VideoAsset struct {
	Status     string
	PlaybackID string
	Duration   float64
}

// VideoHost stores and streams the tutorial videos.
type VideoHost interface {
	// CreateUpload opens a direct upload that browsers of corsOrigin may use.
	CreateUpload(ctx context.Context, corsOrigin string) (VideoUpload, error)
	GetUpload(ctx context.Context, id string) (VideoUpload, error)
	GetAsset(ctx context.Context, id string) (VideoAsset, error)
}
