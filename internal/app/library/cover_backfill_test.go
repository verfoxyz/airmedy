package library

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"airmedy/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCoverIndex stands in for the SQLite identity lookup. A pending row is
// consumed by the attach so a second pass behaves like the real repository.
type fakeCoverIndex struct {
	pending     []string
	attachCalls []string
	err         error
}

func (f *fakeCoverIndex) TracksAwaitingCover(context.Context, string, string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.pending, nil
}

func (f *fakeCoverIndex) AttachCoverByIdentity(_ context.Context, _ string, _ string, artworkKey string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.attachCalls = append(f.attachCalls, artworkKey)
	changed := f.pending
	f.pending = nil
	return changed, nil
}

func (f *fakeCoverIndex) TrackCoverIdentities(context.Context) ([]domain.CatalogIdentity, error) {
	return nil, nil
}

type countingArtworkCache struct {
	domain.ArtworkCache
	saved [][]byte
}

func (c *countingArtworkCache) Save(_ context.Context, data []byte, _ string) (string, error) {
	c.saved = append(c.saved, data)
	return "cover.jpg", nil
}

// coverTrackRepo answers only the row lookup the backfill needs after a write.
type coverTrackRepo struct {
	domain.TrackRepository
	tracks map[string]*domain.TrackDTO
}

func (r *coverTrackRepo) GetByID(_ context.Context, id string) (*domain.TrackDTO, error) {
	return r.tracks[id], nil
}

func newCoverBackfillService(index domain.TrackCoverIndex, cache domain.ArtworkCache, tracks domain.TrackRepository) *LibraryService {
	return &LibraryService{
		trackRepo:       tracks,
		artworkCache:    cache,
		trackCoverIndex: index,
		logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// TestAttachCoverByIdentityBackfillsRowsWithoutArtwork is the promoted-artwork
// regression: the image the search page cached lands on the imported row.
func TestAttachCoverByIdentityBackfillsRowsWithoutArtwork(t *testing.T) {
	index := &fakeCoverIndex{pending: []string{"local-1"}}
	cache := &countingArtworkCache{}
	repo := &coverTrackRepo{tracks: map[string]*domain.TrackDTO{
		"local-1": {Track: domain.Track{ID: "local-1", Title: "EVERLASTING"}},
	}}
	svc := newCoverBackfillService(index, cache, repo)

	attached, err := svc.AttachCoverByIdentity(context.Background(), "WY", " 3439390722 ", []byte("jpeg-bytes"), "image/jpeg")
	require.NoError(t, err)
	assert.Equal(t, 1, attached)
	require.Len(t, cache.saved, 1)
	assert.Equal(t, []byte("jpeg-bytes"), cache.saved[0])
	assert.Equal(t, []string{"cover.jpg"}, index.attachCalls)
}

// TestAttachCoverByIdentityDoesNothingWhenEveryRowHasArtwork: the lookup runs on
// every cover hit, so the empty case must not write anything.
func TestAttachCoverByIdentityDoesNothingWhenEveryRowHasArtwork(t *testing.T) {
	index := &fakeCoverIndex{}
	cache := &countingArtworkCache{}
	svc := newCoverBackfillService(index, cache, &coverTrackRepo{})

	attached, err := svc.AttachCoverByIdentity(context.Background(), "wy", "42", []byte("jpeg-bytes"), "image/jpeg")
	require.NoError(t, err)
	assert.Equal(t, 0, attached)
	assert.Empty(t, cache.saved)
	assert.Empty(t, index.attachCalls)
}

// TestAttachCoverByIdentitySavesOnlyOnce is the "shared album cover" case: the
// second image request for the same identity finds nothing pending.
func TestAttachCoverByIdentitySavesOnlyOnce(t *testing.T) {
	index := &fakeCoverIndex{pending: []string{"local-1"}}
	cache := &countingArtworkCache{}
	repo := &coverTrackRepo{tracks: map[string]*domain.TrackDTO{
		"local-1": {Track: domain.Track{ID: "local-1", ArtworkKey: "cover.jpg"}},
	}}
	svc := newCoverBackfillService(index, cache, repo)

	_, err := svc.AttachCoverByIdentity(context.Background(), "wy", "42", []byte("jpeg-bytes"), "image/jpeg")
	require.NoError(t, err)
	attached, err := svc.AttachCoverByIdentity(context.Background(), "wy", "42", []byte("jpeg-bytes"), "image/jpeg")
	require.NoError(t, err)

	assert.Equal(t, 0, attached)
	assert.Len(t, cache.saved, 1, "the artwork cache is written once")
	assert.Len(t, index.attachCalls, 1)
}

// TestAttachCoverByIdentityReportsAFailedLookup keeps the error visible to the
// caller, which logs it as a warning.
func TestAttachCoverByIdentityReportsAFailedLookup(t *testing.T) {
	svc := newCoverBackfillService(&fakeCoverIndex{err: errors.New("db is locked")}, &countingArtworkCache{}, &coverTrackRepo{})

	_, err := svc.AttachCoverByIdentity(context.Background(), "wy", "42", []byte("jpeg-bytes"), "image/jpeg")
	require.Error(t, err)
}
