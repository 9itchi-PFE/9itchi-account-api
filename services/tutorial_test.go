package services

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"9itchi-account-api/core"
	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
	"9itchi-account-api/repositories"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	tutorialA = "11111111-1111-4111-8111-111111111111"
	tutorialB = "22222222-2222-4222-8222-222222222222"
	studentID = "33333333-3333-4333-8333-333333333333"
)

type fakeTutorials struct {
	items    []db.Tutorial
	progress []db.TutorialProgress
	saved    []db.TutorialProgress
	seen     map[string]bool
}

func (f *fakeTutorials) List(context.Context) ([]db.Tutorial, error) {
	return append([]db.Tutorial(nil), f.items...), nil
}
func (f *fakeTutorials) Get(_ context.Context, id string) (*db.Tutorial, error) {
	for i := range f.items {
		if f.items[i].ID == id {
			c := f.items[i]
			return &c, nil
		}
	}
	return nil, repositories.ErrNotFound
}
func (f *fakeTutorials) Create(_ context.Context, t *db.Tutorial) (*db.Tutorial, error) {
	c := *t
	c.ID = tutorialA
	f.items = append(f.items, c)
	return &c, nil
}
func (f *fakeTutorials) Update(_ context.Context, t *db.Tutorial) (*db.Tutorial, error) {
	old, err := f.Get(context.Background(), t.ID)
	if err != nil {
		return nil, err
	}
	old.Title, old.Description, old.Status, old.Welcome = t.Title, t.Description, t.Status, t.Welcome
	return old, nil
}
func (f *fakeTutorials) SetVideo(_ context.Context, id, assetID, playbackID string, duration int, errored bool) error {
	for i := range f.items {
		if f.items[i].ID == id {
			f.items[i].AssetID, f.items[i].PlaybackID, f.items[i].Duration, f.items[i].Errored = assetID, playbackID, duration, errored
		}
	}
	return nil
}
func (f *fakeTutorials) Progress(context.Context, string) ([]db.TutorialProgress, error) {
	return f.progress, nil
}
func (f *fakeTutorials) SaveProgress(_ context.Context, _ string, p db.TutorialProgress) error {
	f.saved = append(f.saved, p)
	return nil
}
func (f *fakeTutorials) Stats(context.Context) ([]db.TutorialStats, error) {
	return []db.TutorialStats{{TutorialID: tutorialA, Plays: 3, Completions: 2}}, nil
}
func (f *fakeTutorials) WelcomeSeen(_ context.Context, userID, id string) (bool, error) {
	return f.seen[userID+id], nil
}
func (f *fakeTutorials) MarkWelcomeSeen(_ context.Context, userID, id string) error {
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	f.seen[userID+id] = true
	return nil
}

type fakeHost struct {
	upload core.VideoUpload
	asset  core.VideoAsset
	err    error
	origin string
}

func (h *fakeHost) CreateUpload(_ context.Context, origin string) (core.VideoUpload, error) {
	h.origin = origin
	return core.VideoUpload{ID: "up1", URL: "https://upload.example/up1"}, h.err
}
func (h *fakeHost) GetUpload(context.Context, string) (core.VideoUpload, error) {
	return h.upload, h.err
}
func (h *fakeHost) GetAsset(context.Context, string) (core.VideoAsset, error) { return h.asset, h.err }

func ready(id string, welcome bool) db.Tutorial {
	return db.Tutorial{ID: id, Title: "t", Status: tutorialPublished, Welcome: welcome, PlaybackID: "p-" + id[:2], Duration: 100}
}

func TestTutorialListShowsOnlyWatchableOnesAndTheWelcomeOnce(t *testing.T) {
	draft := ready(tutorialB, false)
	draft.Status = tutorialDraft
	repo := &fakeTutorials{items: []db.Tutorial{ready(tutorialA, true), draft}, progress: []db.TutorialProgress{{TutorialID: tutorialA, Position: 40, Percent: 40}}}
	svc := NewTutorialService(repo, nil, "")

	res, apiErr := svc.List(context.Background(), studentID)
	require.Nil(t, apiErr)
	require.Len(t, res.Items, 1)
	assert.Equal(t, 40, res.Items[0].Position)
	require.NotNil(t, res.Welcome)
	assert.Equal(t, tutorialA, *res.Welcome)

	require.Nil(t, svc.MarkWelcomeSeen(context.Background(), studentID, tutorialA))
	res, apiErr = svc.List(context.Background(), studentID)
	require.Nil(t, apiErr)
	assert.Nil(t, res.Welcome)

	// The team pushes another video: it pops up once too.
	repo.items[0].Welcome = false
	repo.items[1] = ready(tutorialB, true)
	res, apiErr = svc.List(context.Background(), studentID)
	require.Nil(t, apiErr)
	require.NotNil(t, res.Welcome)
	assert.Equal(t, tutorialB, *res.Welcome)

	for _, id := range []string{"abc", studentID} {
		apiErr = svc.MarkWelcomeSeen(context.Background(), studentID, id)
		require.NotNil(t, apiErr, id)
		assert.Equal(t, http.StatusNotFound, apiErr.Code, id)
	}
}

func TestTutorialProgressUsesTheMeasuredLength(t *testing.T) {
	repo := &fakeTutorials{items: []db.Tutorial{ready(tutorialA, false)}}
	svc := NewTutorialService(repo, nil, "")
	for _, c := range []struct {
		event     string
		at        float64
		percent   int
		completed bool
	}{{"heartbeat", 50, 50, false}, {"pause", 90, 90, true}, {"pause", 500, 100, true}, {"ended", 1, 100, true}} {
		apiErr := svc.SaveProgress(context.Background(), studentID, tutorialA, api.TutorialProgressRequest{Event: c.event, CurrentTime: c.at, Duration: 1})
		require.Nil(t, apiErr, c.event)
		got := repo.saved[len(repo.saved)-1]
		assert.Equal(t, c.percent, got.Percent, "%s at %v", c.event, c.at)
		assert.Equal(t, c.completed, got.Completed, "%s at %v", c.event, c.at)
	}
}

func TestTutorialProgressRefusesBadReportsAndHiddenVideos(t *testing.T) {
	draft := ready(tutorialB, false)
	draft.Status = tutorialDraft
	repo := &fakeTutorials{items: []db.Tutorial{ready(tutorialA, false), draft}}
	svc := NewTutorialService(repo, nil, "")
	for name, c := range map[string]struct {
		id   string
		req  api.TutorialProgressRequest
		code int
	}{
		"unknown event": {tutorialA, api.TutorialProgressRequest{Event: "seek", Duration: 10}, http.StatusBadRequest},
		"negative time": {tutorialA, api.TutorialProgressRequest{Event: "play", CurrentTime: -1, Duration: 10}, http.StatusBadRequest},
		"no duration":   {tutorialA, api.TutorialProgressRequest{Event: "play"}, http.StatusBadRequest},
		"not an id":     {"abc", api.TutorialProgressRequest{Event: "play", Duration: 10}, http.StatusNotFound},
		"draft":         {tutorialB, api.TutorialProgressRequest{Event: "play", Duration: 10}, http.StatusNotFound},
		"unknown":       {studentID, api.TutorialProgressRequest{Event: "play", Duration: 10}, http.StatusNotFound},
	} {
		apiErr := svc.SaveProgress(context.Background(), studentID, c.id, c.req)
		require.NotNil(t, apiErr, name)
		assert.Equal(t, c.code, apiErr.Code, name)
	}
	assert.Empty(t, repo.saved)
}

func TestTutorialVideoBecomesWatchableOnceTheHostIsDone(t *testing.T) {
	repo := &fakeTutorials{items: []db.Tutorial{{ID: tutorialA, Title: "t", Status: tutorialPublished, UploadID: "up1"}}}
	host := &fakeHost{upload: core.VideoUpload{Status: "waiting"}}
	svc := NewTutorialService(repo, host, "")

	res, apiErr := svc.AdminList(context.Background())
	require.Nil(t, apiErr)
	assert.True(t, res.Items[0].Processing)

	host.upload = core.VideoUpload{Status: "asset_created", AssetID: "a1"}
	host.asset = core.VideoAsset{Status: "preparing", PlaybackID: "pb"}
	res, _ = svc.AdminList(context.Background())
	assert.True(t, res.Items[0].Processing)

	host.asset = core.VideoAsset{Status: "ready", PlaybackID: "pb", Duration: 35.8}
	res, _ = svc.AdminList(context.Background())
	assert.False(t, res.Items[0].Processing)
	assert.Equal(t, 36, res.Items[0].Duration)
	assert.Equal(t, 3, res.Items[0].Plays)
	assert.Equal(t, "pb", repo.items[0].PlaybackID)
}

func TestTutorialUploadThatFailsIsShownAsFailed(t *testing.T) {
	repo := &fakeTutorials{items: []db.Tutorial{{ID: tutorialA, Title: "t", UploadID: "up1"}}}
	svc := NewTutorialService(repo, &fakeHost{upload: core.VideoUpload{Status: "timed_out"}}, "")
	res, apiErr := svc.AdminList(context.Background())
	require.Nil(t, apiErr)
	assert.True(t, res.Items[0].Failed)
	assert.False(t, res.Items[0].Processing)
}

func TestTutorialListSurvivesAHostThatDoesNotAnswer(t *testing.T) {
	repo := &fakeTutorials{items: []db.Tutorial{{ID: tutorialA, Status: tutorialPublished, UploadID: "up1"}, ready(tutorialB, false)}}
	svc := NewTutorialService(repo, &fakeHost{err: errors.New("down")}, "")
	res, apiErr := svc.List(context.Background(), studentID)
	require.Nil(t, apiErr)
	require.Len(t, res.Items, 1)
}

func TestTutorialCreate(t *testing.T) {
	req := api.TutorialRequest{Title: " Connecter Gmail ", Status: "draft", Welcome: true}

	_, apiErr := NewTutorialService(&fakeTutorials{}, nil, "").Create(context.Background(), req)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.Code)

	_, apiErr = NewTutorialService(&fakeTutorials{}, &fakeHost{err: errors.New("down")}, "").Create(context.Background(), req)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.Code)

	repo, host := &fakeTutorials{}, &fakeHost{}
	res, apiErr := NewTutorialService(repo, host, "https://exemple.tn/").Create(context.Background(), req)
	require.Nil(t, apiErr)
	assert.Equal(t, "https://upload.example/up1", res.UploadURL)
	assert.Equal(t, "https://exemple.tn", host.origin)
	assert.Equal(t, "Connecter Gmail", repo.items[0].Title)
	assert.False(t, repo.items[0].Welcome, "a draft never greets students")

	for _, bad := range []api.TutorialRequest{{Status: "draft"}, {Title: "x", Status: "live"}} {
		_, apiErr = NewTutorialService(&fakeTutorials{}, &fakeHost{}, "").Create(context.Background(), bad)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.Code)
	}
}
