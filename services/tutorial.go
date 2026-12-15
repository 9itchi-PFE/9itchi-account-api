package services

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"9itchi-account-api/core"
	"9itchi-account-api/models"
	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
	"9itchi-account-api/repositories"
	"9itchi-account-api/utils"

	"go.uber.org/zap"
)

const (
	maxTutorialTitle       = 120
	maxTutorialDescription = 500
	// watched: this share of a video counts as having seen it.
	watchedPercent = 90

	tutorialDraft     = "draft"
	tutorialPublished = "published"
)

var progressEvents = map[string]bool{"play": true, "pause": true, "heartbeat": true, "ended": true}

// TutorialService is the team's video tutorials: students watch the published ones, admins upload and publish.
type TutorialService interface {
	// GET /tutorials: the watchable videos, the caller's progress, and the popup video while not closed
	List(ctx context.Context, userID string) (*api.ListTutorialsResponse, *models.ApiError)
	// POST /tutorials/:id/progress: what the player reports
	SaveProgress(ctx context.Context, userID, id string, req api.TutorialProgressRequest) *models.ApiError
	// POST /tutorials/:id/seen: the caller closed the popup of this video
	MarkWelcomeSeen(ctx context.Context, userID, id string) *models.ApiError
	// GET /admin/tutorials: every video with its counts
	AdminList(ctx context.Context) (*api.ListAdminTutorialsResponse, *models.ApiError)
	// POST /admin/tutorials: opens the upload the browser sends the file to (503 while Mux is not configured)
	Create(ctx context.Context, req api.TutorialRequest) (*api.CreateTutorialResponse, *models.ApiError)
	// PUT /admin/tutorials/:id: words, status and welcome (the file is not replaced)
	Update(ctx context.Context, id string, req api.TutorialRequest) (*api.AdminTutorialResponse, *models.ApiError)
}

type tutorialService struct {
	tutorials  repositories.TutorialRepository
	videos     core.VideoHost // nil while Mux is not configured
	corsOrigin string
}

func NewTutorialService(tutorials repositories.TutorialRepository, videos core.VideoHost, corsOrigin string) TutorialService {
	return &tutorialService{tutorials: tutorials, videos: videos, corsOrigin: strings.TrimRight(corsOrigin, "/")}
}

// load reads the tutorials, asking the video host about the ones it was still preparing. A host that does not
// answer leaves them as they are: the next read asks again.
func (s *tutorialService) load(ctx context.Context) ([]db.Tutorial, error) {
	items, err := s.tutorials.List(ctx)
	if err != nil || s.videos == nil {
		return items, err
	}
	for i := range items {
		t := &items[i]
		if t.PlaybackID != "" || t.Errored {
			continue
		}
		if err := s.refresh(ctx, t); err != nil {
			utils.Logger.Warn("refresh tutorial video", zap.String("tutorial_id", t.ID), zap.Error(err))
		}
	}
	return items, nil
}

func (s *tutorialService) refresh(ctx context.Context, t *db.Tutorial) error {
	upload, err := s.videos.GetUpload(ctx, t.UploadID)
	if err != nil {
		return err
	}
	switch {
	case upload.Status == "errored" || upload.Status == "cancelled" || upload.Status == "timed_out":
		t.Errored = true
	case upload.AssetID == "":
		return nil
	default:
		asset, err := s.videos.GetAsset(ctx, upload.AssetID)
		if err != nil {
			return err
		}
		switch {
		case asset.Status == "errored":
			t.Errored = true
		case asset.Status != "ready" || asset.PlaybackID == "":
			return nil
		default:
			t.PlaybackID, t.Duration = asset.PlaybackID, int(math.Round(asset.Duration))
		}
		t.AssetID = upload.AssetID
	}
	return s.tutorials.SetVideo(ctx, t.ID, t.AssetID, t.PlaybackID, t.Duration, t.Errored)
}

func (s *tutorialService) List(ctx context.Context, userID string) (*api.ListTutorialsResponse, *models.ApiError) {
	items, err := s.load(ctx)
	if err != nil {
		return nil, internalError("list tutorials", err)
	}
	progress, err := s.tutorials.Progress(ctx, userID)
	if err != nil {
		return nil, internalError("tutorial progress", err)
	}
	mine := make(map[string]db.TutorialProgress, len(progress))
	for _, p := range progress {
		mine[p.TutorialID] = p
	}
	res := &api.ListTutorialsResponse{Items: []api.TutorialResponse{}}
	for _, t := range items {
		if t.Status != tutorialPublished || t.PlaybackID == "" {
			continue
		}
		p := mine[t.ID]
		res.Items = append(res.Items, api.TutorialResponse{
			ID: t.ID, Title: t.Title, Description: t.Description, Duration: t.Duration, PlaybackID: t.PlaybackID,
			Position: p.Position, Percent: p.Percent, Completed: p.Completed,
		})
		if t.Welcome {
			seen, err := s.tutorials.WelcomeSeen(ctx, userID, t.ID)
			if err != nil {
				return nil, internalError("tutorial welcome", err)
			}
			if !seen {
				id := t.ID
				res.Welcome = &id
			}
		}
	}
	return res, nil
}

func (s *tutorialService) SaveProgress(ctx context.Context, userID, id string, req api.TutorialProgressRequest) *models.ApiError {
	if !progressEvents[req.Event] || req.CurrentTime < 0 || req.Duration <= 0 {
		return badRequest("event must be play, pause, heartbeat or ended, with current_time and duration in seconds")
	}
	if !isUUID(id) {
		return apiError(http.StatusNotFound, "tutorial not found")
	}
	t, err := s.tutorials.Get(ctx, id)
	if err != nil {
		return tutorialError("get tutorial", err)
	}
	if t.Status != tutorialPublished || t.PlaybackID == "" {
		return apiError(http.StatusNotFound, "tutorial not found")
	}
	// The length Mux measured counts, not the one the browser says.
	length := float64(t.Duration)
	if length <= 0 {
		length = req.Duration
	}
	at := math.Min(req.CurrentTime, length)
	percent := int(math.Round(at / length * 100))
	if req.Event == "ended" {
		percent = 100
	}
	p := db.TutorialProgress{TutorialID: id, Position: int(math.Round(at)), Percent: percent, Completed: percent >= watchedPercent}
	if err := s.tutorials.SaveProgress(ctx, userID, p); err != nil {
		return internalError("save tutorial progress", err)
	}
	return nil
}

func (s *tutorialService) MarkWelcomeSeen(ctx context.Context, userID, id string) *models.ApiError {
	if !isUUID(id) {
		return apiError(http.StatusNotFound, "tutorial not found")
	}
	if _, err := s.tutorials.Get(ctx, id); err != nil {
		return tutorialError("get tutorial", err)
	}
	if err := s.tutorials.MarkWelcomeSeen(ctx, userID, id); err != nil {
		return internalError("mark tutorial welcome seen", err)
	}
	return nil
}

func (s *tutorialService) AdminList(ctx context.Context) (*api.ListAdminTutorialsResponse, *models.ApiError) {
	items, err := s.load(ctx)
	if err != nil {
		return nil, internalError("list tutorials", err)
	}
	counts, apiErr := s.counts(ctx)
	if apiErr != nil {
		return nil, apiErr
	}
	res := &api.ListAdminTutorialsResponse{Items: make([]api.AdminTutorialResponse, 0, len(items))}
	for i := range items {
		res.Items = append(res.Items, adminTutorial(&items[i], counts[items[i].ID]))
	}
	return res, nil
}

func (s *tutorialService) counts(ctx context.Context) (map[string]db.TutorialStats, *models.ApiError) {
	stats, err := s.tutorials.Stats(ctx)
	if err != nil {
		return nil, internalError("tutorial stats", err)
	}
	out := make(map[string]db.TutorialStats, len(stats))
	for _, st := range stats {
		out[st.TutorialID] = st
	}
	return out, nil
}

func (s *tutorialService) Create(ctx context.Context, req api.TutorialRequest) (*api.CreateTutorialResponse, *models.ApiError) {
	t, apiErr := cleanTutorial(req)
	if apiErr != nil {
		return nil, apiErr
	}
	if s.videos == nil {
		return nil, apiError(http.StatusServiceUnavailable, "video hosting is not configured")
	}
	upload, err := s.videos.CreateUpload(ctx, s.corsOrigin)
	if err != nil {
		utils.Logger.Error("create video upload", zap.Error(err))
		return nil, apiError(http.StatusBadGateway, "the video host did not answer")
	}
	t.UploadID = upload.ID
	created, err := s.tutorials.Create(ctx, t)
	if err != nil {
		return nil, tutorialError("create tutorial", err)
	}
	return &api.CreateTutorialResponse{ID: created.ID, UploadURL: upload.URL}, nil
}

func (s *tutorialService) Update(ctx context.Context, id string, req api.TutorialRequest) (*api.AdminTutorialResponse, *models.ApiError) {
	t, apiErr := cleanTutorial(req)
	if apiErr != nil {
		return nil, apiErr
	}
	if !isUUID(id) {
		return nil, apiError(http.StatusNotFound, "tutorial not found")
	}
	t.ID = id
	updated, err := s.tutorials.Update(ctx, t)
	if err != nil {
		return nil, tutorialError("update tutorial", err)
	}
	counts, apiErr := s.counts(ctx)
	if apiErr != nil {
		return nil, apiErr
	}
	v := adminTutorial(updated, counts[id])
	return &v, nil
}

// cleanTutorial trims and checks what an admin sent. A draft never greets students.
func cleanTutorial(req api.TutorialRequest) (*db.Tutorial, *models.ApiError) {
	title, description := strings.TrimSpace(req.Title), strings.TrimSpace(req.Description)
	if title == "" || utf8.RuneCountInString(title) > maxTutorialTitle {
		return nil, badRequest("title must be 1 to 120 characters")
	}
	if utf8.RuneCountInString(description) > maxTutorialDescription {
		return nil, badRequest("description must be at most 500 characters")
	}
	if req.Status != tutorialDraft && req.Status != tutorialPublished {
		return nil, badRequest("status must be draft or published")
	}
	return &db.Tutorial{Title: title, Description: description, Status: req.Status, Welcome: req.Welcome && req.Status == tutorialPublished}, nil
}

func adminTutorial(t *db.Tutorial, st db.TutorialStats) api.AdminTutorialResponse {
	return api.AdminTutorialResponse{
		ID: t.ID, Title: t.Title, Description: t.Description, Duration: t.Duration, Status: t.Status, Welcome: t.Welcome,
		Plays: st.Plays, Completions: st.Completions, Processing: t.PlaybackID == "" && !t.Errored, Failed: t.Errored,
	}
}

func tutorialError(op string, err error) *models.ApiError {
	if errors.Is(err, repositories.ErrNotFound) {
		return apiError(http.StatusNotFound, "tutorial not found")
	}
	return internalError(op, err)
}
