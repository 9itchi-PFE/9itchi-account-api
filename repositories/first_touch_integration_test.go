//go:build integration

package repositories

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFirstTouchIsSavedAtCreationAndNeverChanges(t *testing.T) {
	repo := NewUserRepository(newTestStore(t))
	ctx := context.Background()
	ref, src, landing := "chatgpt.com", "chatgpt-com", "/offres/:id"

	old, err := repo.Create(ctx, newUser("old@example.com"))
	require.NoError(t, err)
	assert.Nil(t, old.FirstReferrer, "an account without a touch keeps NULLs")

	u := newUser("touch@example.com")
	u.FirstReferrer, u.FirstUTMSource, u.FirstLanding = &ref, &src, &landing
	created, err := repo.Create(ctx, u)
	require.NoError(t, err)
	require.NotNil(t, created.FirstReferrer)
	assert.Equal(t, "chatgpt.com", *created.FirstReferrer)
	assert.Nil(t, created.FirstUTMMedium)

	// No later write names those columns.
	_, err = repo.UpdateProfile(ctx, created.ID, "New name", ProfilePatch{City: &landing})
	require.NoError(t, err)
	_, err = repo.MarkEmailVerified(ctx, created.ID)
	require.NoError(t, err)
	got, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "chatgpt.com", *got.FirstReferrer)
	assert.Equal(t, "/offres/:id", *got.FirstLanding)
}
