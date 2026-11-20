package sqlite

import (
	"context"
	"log/slog"
	"testing"

	"airmedy/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openCoverDB opens the schema in one connection: ":memory:" gives every pooled
// connection its own empty database, and the backfill runs inside a transaction.
func openCoverDB(t *testing.T) *DB {
	t.Helper()
	db, err := NewDB(":memory:", slog.Default())
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func seedCoverTrack(t *testing.T, tracks domain.TrackRepository, albumID, id, artworkKey string) {
	t.Helper()
	require.NoError(t, tracks.Upsert(context.Background(), &domain.Track{
		ID:           id,
		Path:         "/music/" + id + ".flac",
		Title:        id,
		AlbumID:      albumID,
		Duration:     200,
		Availability: domain.AvailabilityReady,
		Provider:     "wy",
		ExternalID:   "3439390722",
		ArtworkKey:   artworkKey,
	}))
}

// TestTrackCoverIndexAttachesTheCoverOnlyToRowsWithoutOne: a downloaded row that
// arrived without artwork takes the cached cover, its album does too, and a
// second pass has nothing left to write.
func TestTrackCoverIndexAttachesTheCoverOnlyToRowsWithoutOne(t *testing.T) {
	db := openCoverDB(t)
	ctx := context.Background()
	albums := NewAlbumRepository(db)
	tracks := NewTrackRepository(db)
	require.NoError(t, albums.Save(ctx, &domain.Album{ID: "album-1", Title: "EVERLASTING"}))
	seedCoverTrack(t, tracks, "album-1", "local-1", "")

	index := NewTrackCoverRepository(db)

	pending, err := index.TracksAwaitingCover(ctx, "WY", " 3439390722 ")
	require.NoError(t, err)
	assert.Equal(t, []string{"local-1"}, pending)

	changed, err := index.AttachCoverByIdentity(ctx, "wy", "3439390722", "cached-cover.jpg")
	require.NoError(t, err)
	assert.Equal(t, []string{"local-1"}, changed)

	row, err := tracks.GetByID(ctx, "local-1")
	require.NoError(t, err)
	assert.Equal(t, "cached-cover.jpg", row.ArtworkKey)

	album, err := albums.GetByID(ctx, "album-1")
	require.NoError(t, err)
	assert.Equal(t, "cached-cover.jpg", album.ArtworkKey)

	pending, err = index.TracksAwaitingCover(ctx, "wy", "3439390722")
	require.NoError(t, err)
	assert.Empty(t, pending, "the second pass must find nothing to backfill")

	changed, err = index.AttachCoverByIdentity(ctx, "wy", "3439390722", "other-cover.jpg")
	require.NoError(t, err)
	assert.Empty(t, changed)

	row, err = tracks.GetByID(ctx, "local-1")
	require.NoError(t, err)
	assert.Equal(t, "cached-cover.jpg", row.ArtworkKey, "a repeat hit must not rewrite the key")
}

// TestTrackCoverIdentitiesListsOnlyRowsWithoutACover backs the startup sweep:
// it must see every remote identity still missing artwork and nothing else.
func TestTrackCoverIdentitiesListsOnlyRowsWithoutACover(t *testing.T) {
	db := openCoverDB(t)
	ctx := context.Background()
	tracks := NewTrackRepository(db)
	require.NoError(t, tracks.Upsert(ctx, &domain.Track{
		ID: "a", Path: "/music/a.flac", Title: "a",
		Availability: domain.AvailabilityReady, Provider: "wy", ExternalID: "2",
	}))
	require.NoError(t, tracks.Upsert(ctx, &domain.Track{
		ID: "b", Path: "/music/b.flac", Title: "b",
		Availability: domain.AvailabilityReady, Provider: "kg", ExternalID: "9",
	}))
	require.NoError(t, tracks.Upsert(ctx, &domain.Track{
		ID: "c", Path: "/music/c.flac", Title: "c",
		Availability: domain.AvailabilityReady, Provider: "wy", ExternalID: "1", ArtworkKey: "cover.jpg",
	}))
	require.NoError(t, tracks.Upsert(ctx, &domain.Track{
		ID: "d", Path: "/music/d.flac", Title: "d", Availability: domain.AvailabilityReady,
	}))

	identities, err := NewTrackCoverRepository(db).TrackCoverIdentities(ctx)
	require.NoError(t, err)
	assert.Equal(t, []domain.CatalogIdentity{
		{Provider: "kg", ExternalID: "9"},
		{Provider: "wy", ExternalID: "2"},
	}, identities)
}

// TestTrackCoverIndexKeepsArtworkExtractedFromTheFile: a row (and album) that
// already has a cover is not a backfill target.
func TestTrackCoverIndexKeepsArtworkExtractedFromTheFile(t *testing.T) {
	db := openCoverDB(t)
	ctx := context.Background()
	albums := NewAlbumRepository(db)
	tracks := NewTrackRepository(db)
	require.NoError(t, albums.Save(ctx, &domain.Album{ID: "album-1", Title: "EVERLASTING", ArtworkKey: "album-art.jpg"}))
	seedCoverTrack(t, tracks, "album-1", "local-1", "embedded.jpg")

	index := NewTrackCoverRepository(db)

	pending, err := index.TracksAwaitingCover(ctx, "wy", "3439390722")
	require.NoError(t, err)
	assert.Empty(t, pending)

	changed, err := index.AttachCoverByIdentity(ctx, "wy", "3439390722", "cached-cover.jpg")
	require.NoError(t, err)
	assert.Empty(t, changed)

	row, err := tracks.GetByID(ctx, "local-1")
	require.NoError(t, err)
	assert.Equal(t, "embedded.jpg", row.ArtworkKey)

	album, err := albums.GetByID(ctx, "album-1")
	require.NoError(t, err)
	assert.Equal(t, "album-art.jpg", album.ArtworkKey)
}

// TestTrackUpsertDoesNotEmptyAnAttachedCover: the rescan of a file without
// embedded art reports an empty key, and that must not erase the backfilled one.
func TestTrackUpsertDoesNotEmptyAnAttachedCover(t *testing.T) {
	db := openCoverDB(t)
	ctx := context.Background()
	tracks := NewTrackRepository(db)
	seedCoverTrack(t, tracks, "", "local-1", "cached-cover.jpg")

	seedCoverTrack(t, tracks, "", "local-1", "")
	row, err := tracks.GetByID(ctx, "local-1")
	require.NoError(t, err)
	assert.Equal(t, "cached-cover.jpg", row.ArtworkKey)

	// A new non-empty value still wins: the scan is authoritative when it has art.
	seedCoverTrack(t, tracks, "", "local-1", "new-art.jpg")
	row, err = tracks.GetByID(ctx, "local-1")
	require.NoError(t, err)
	assert.Equal(t, "new-art.jpg", row.ArtworkKey)
}

// TestAlbumUpsertDoesNotEmptyAnAttachedCover mirrors the track rule for grids,
// which read albums.artwork_key.
func TestAlbumUpsertDoesNotEmptyAnAttachedCover(t *testing.T) {
	db := openCoverDB(t)
	ctx := context.Background()
	albums := NewAlbumRepository(db)
	require.NoError(t, albums.Save(ctx, &domain.Album{ID: "album-1", Title: "EVERLASTING", ArtworkKey: "cached-cover.jpg"}))

	require.NoError(t, albums.Upsert(ctx, &domain.Album{ID: "album-1", Title: "EVERLASTING"}))
	album, err := albums.GetByID(ctx, "album-1")
	require.NoError(t, err)
	assert.Equal(t, "cached-cover.jpg", album.ArtworkKey)

	require.NoError(t, albums.Upsert(ctx, &domain.Album{ID: "album-1", Title: "EVERLASTING", ArtworkKey: "new-art.jpg"}))
	album, err = albums.GetByID(ctx, "album-1")
	require.NoError(t, err)
	assert.Equal(t, "new-art.jpg", album.ArtworkKey)
}
