package db

import "time"

// Tutorial is a row of tutorials. PlaybackID is empty while Mux is still preparing the video.
type Tutorial struct {
	ID          string    `db:"id"`
	Title       string    `db:"title"`
	Description string    `db:"description"`
	Status      string    `db:"status"`
	Welcome     bool      `db:"welcome"`
	Position    int       `db:"position"`
	UploadID    string    `db:"upload_id"`
	AssetID     string    `db:"asset_id"`
	PlaybackID  string    `db:"playback_id"`
	Duration    int       `db:"duration"`
	Errored     bool      `db:"errored"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

// TutorialProgress is how far one student got in one tutorial (Position in seconds, Percent the furthest reached).
type TutorialProgress struct {
	TutorialID string `db:"tutorial_id"`
	Position   int    `db:"position"`
	Percent    int    `db:"percent"`
	Completed  bool   `db:"completed"`
}

// TutorialStats counts the students who started and who finished one tutorial.
type TutorialStats struct {
	TutorialID  string `db:"tutorial_id"`
	Plays       int    `db:"plays"`
	Completions int    `db:"completions"`
}
