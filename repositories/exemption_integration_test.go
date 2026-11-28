//go:build integration

package repositories

import (
	"context"
	"testing"

	"9itchi-account-api/models/db"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVerificationExemptions(t *testing.T) {
	store := newTestStore(t)
	users, exemptions := NewUserRepository(store), NewVerificationExemptionRepository(store)
	ctx := context.Background()

	admin, err := users.Create(ctx, newUser("admin@example.com"))
	require.NoError(t, err)

	created, err := exemptions.Create(ctx, &db.VerificationExemption{Domain: "iit.ens.tn", CreatedBy: &admin.ID})
	require.NoError(t, err)
	assert.Equal(t, "iit.ens.tn", created.Domain)
	require.NotNil(t, created.CreatedBy)
	assert.Equal(t, admin.ID, *created.CreatedBy)
	assert.False(t, created.CreatedAt.IsZero())
	_, err = exemptions.Create(ctx, &db.VerificationExemption{Domain: "enis.tn"})
	require.NoError(t, err)

	_, err = exemptions.Create(ctx, &db.VerificationExemption{Domain: "iit.ens.tn"})
	assert.ErrorIs(t, err, ErrConflict)

	list, err := exemptions.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "enis.tn", list[0].Domain, "sorted by domain")
	assert.Equal(t, "iit.ens.tn", list[1].Domain)

	ok, err := exemptions.Exists(ctx, "iit.ens.tn")
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = exemptions.Exists(ctx, "sub.iit.ens.tn")
	require.NoError(t, err)
	assert.False(t, ok, "exact match only")

	require.NoError(t, users.Delete(ctx, admin.ID))
	list, err = exemptions.List(ctx)
	require.NoError(t, err)
	assert.Nil(t, list[1].CreatedBy, "removing the admin keeps the exemption")

	require.NoError(t, exemptions.Delete(ctx, "iit.ens.tn"))
	assert.ErrorIs(t, exemptions.Delete(ctx, "iit.ens.tn"), ErrNotFound)
	ok, err = exemptions.Exists(ctx, "iit.ens.tn")
	require.NoError(t, err)
	assert.False(t, ok)
}
