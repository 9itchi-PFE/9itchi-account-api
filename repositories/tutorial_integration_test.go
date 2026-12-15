//go:build integration

package repositories

import (
	"context"
	"testing"

	"9itchi-account-api/models/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTutorialsKeepOneWelcomeAndTheFurthestProgress(t *testing.T) {
	store := newTestStore(t)
	tutorials := NewTutorialRepository(store)
	users := NewUserRepository(store)
	ctx := context.Background()

	first, err := tutorials.Create(ctx, &db.Tutorial{Title: "a", Status: "published", Welcome: true, UploadID: "u1"})
	require.NoError(t, err)
	second, err := tutorials.Create(ctx, &db.Tutorial{Title: "b", Status: "published", Welcome: true, UploadID: "u2"})
	require.NoError(t, err)
	require.NoError(t, tutorials.SetVideo(ctx, second.ID, "asset", "play", 36, false))
	list, err := tutorials.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, first.ID, list[0].ID, "the team's order is the order of creation")
	assert.False(t, list[0].Welcome, "the new welcome video replaced it")
	assert.True(t, list[1].Welcome)
	assert.Equal(t, "play", list[1].PlaybackID)

	_, err = tutorials.Update(ctx, &db.Tutorial{ID: first.ID, Title: "a2", Status: "published", Welcome: true})
	require.NoError(t, err)
	got, err := tutorials.Get(ctx, second.ID)
	require.NoError(t, err)
	assert.False(t, got.Welcome)
	_, err = tutorials.Update(ctx, &db.Tutorial{ID: "00000000-0000-4000-8000-000000000000", Title: "x", Status: "draft"})
	assert.ErrorIs(t, err, ErrNotFound)

	student, err := users.Create(ctx, &db.User{Email: "etudiant@exemple.tn", Name: "n", PasswordHash: "h", Role: "candidate", Status: "active"})
	require.NoError(t, err)
	require.NoError(t, tutorials.SaveProgress(ctx, student.ID, db.TutorialProgress{TutorialID: first.ID, Position: 33, Percent: 92, Completed: true}))
	require.NoError(t, tutorials.SaveProgress(ctx, student.ID, db.TutorialProgress{TutorialID: first.ID, Position: 2, Percent: 5}))
	progress, err := tutorials.Progress(ctx, student.ID)
	require.NoError(t, err)
	require.Len(t, progress, 1)
	assert.Equal(t, db.TutorialProgress{TutorialID: first.ID, Position: 2, Percent: 92, Completed: true}, progress[0])
	stats, err := tutorials.Stats(ctx)
	require.NoError(t, err)
	assert.Equal(t, []db.TutorialStats{{TutorialID: first.ID, Plays: 1, Completions: 1}}, stats)

	seen, err := tutorials.WelcomeSeen(ctx, student.ID, first.ID)
	require.NoError(t, err)
	assert.False(t, seen)
	require.NoError(t, tutorials.MarkWelcomeSeen(ctx, student.ID, first.ID))
	require.NoError(t, tutorials.MarkWelcomeSeen(ctx, student.ID, first.ID))
	seen, err = tutorials.WelcomeSeen(ctx, student.ID, first.ID)
	require.NoError(t, err)
	assert.True(t, seen)
	seen, err = tutorials.WelcomeSeen(ctx, student.ID, second.ID)
	require.NoError(t, err)
	assert.False(t, seen, "another video pops up again")

	require.NoError(t, users.Delete(ctx, student.ID))
	progress, err = tutorials.Progress(ctx, student.ID)
	require.NoError(t, err)
	assert.Empty(t, progress, "erasing the account erases what it watched")
}
