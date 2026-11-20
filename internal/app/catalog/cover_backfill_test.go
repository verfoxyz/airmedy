package catalog

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"airmedy/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type attachCall struct {
	provider   string
	externalID string
	data       []byte
	mime       string
}

// fakeCoverAttacher records what the catalogue service hands to the library.
type fakeCoverAttacher struct {
	mu       sync.Mutex
	calls    []attachCall
	attached int
	err      error
}

func (f *fakeCoverAttacher) AttachCoverByIdentity(_ context.Context, provider, externalID string, data []byte, mime string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, attachCall{provider: provider, externalID: externalID, data: data, mime: mime})
	if f.err != nil {
		return 0, f.err
	}
	return f.attached, nil
}

func (f *fakeCoverAttacher) snapshot() []attachCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]attachCall(nil), f.calls...)
}

// waitForAttach waits for the background backfill instead of sleeping a fixed
// delay: the call sites must return before the write starts.
func waitForAttach(t *testing.T, attacher *fakeCoverAttacher) []attachCall {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if calls := attacher.snapshot(); len(calls) > 0 {
			return calls
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("the cover was never handed to the library")
	return nil
}

// TestCoversBackfillsTheServedImageOntoLocalRows: a search thumbnail resolves
// from the cover cache, and the cached bytes are offered to the library so a row
// imported without artwork gains the same image.
func TestCoversBackfillsTheServedImageOntoLocalRows(t *testing.T) {
	attacher := &fakeCoverAttacher{attached: 1}
	service := NewService(Deps{
		Covers: &fakeCoverCache{asset: "/cover-cache/a.jpg"},
		CoverAssets: fakeCoverAssets{
			data: []byte("jpeg-bytes"),
			mime: "image/jpeg",
		},
		CoverAttacher: attacher,
		Logger:        quietLogger(),
	})

	results := service.Covers(context.Background(), []domain.CatalogCoverRequest{{
		Identity: domain.CatalogIdentity{Provider: "WY", ExternalID: " 3439390722 "},
		URL:      "https://cdn.example/a.jpg",
	}})
	require.Len(t, results, 1)
	assert.Equal(t, "/cover-cache/a.jpg", results[0].URL)

	calls := waitForAttach(t, attacher)
	require.Len(t, calls, 1)
	assert.Equal(t, "wy", calls[0].provider)
	assert.Equal(t, "3439390722", calls[0].externalID)
	assert.Equal(t, []byte("jpeg-bytes"), calls[0].data)
	assert.Equal(t, "image/jpeg", calls[0].mime)
}

// TestResolveTrackCoverBackfillsAnAlreadyCachedImage covers the info-drawer path:
// no download happens, but the row without artwork still takes the image.
func TestResolveTrackCoverBackfillsAnAlreadyCachedImage(t *testing.T) {
	attacher := &fakeCoverAttacher{attached: 1}
	service := NewService(Deps{
		CoverAssets: fakeCoverAssets{
			asset: "/cover-cache/a.jpg",
			data:  []byte("jpeg-bytes"),
			mime:  "image/jpeg",
		},
		CoverAttacher: attacher,
		LocalTracks: fakeLocalTracks{track: &domain.TrackDTO{Track: domain.Track{
			ID:           "local-1",
			Path:         "/music/a.flac",
			Availability: domain.AvailabilityReady,
			Provider:     "wy",
			ExternalID:   "3439390722",
		}}},
		Logger: quietLogger(),
	})

	url, err := service.ResolveTrackCover(context.Background(), "local-1")
	require.NoError(t, err)
	assert.Empty(t, url, "a local row renders through its artwork_key")

	remote := NewService(Deps{
		CoverAssets: fakeCoverAssets{
			asset: "/cover-cache/a.jpg",
			data:  []byte("jpeg-bytes"),
			mime:  "image/jpeg",
		},
		CoverAttacher: attacher,
		LocalTracks: fakeLocalTracks{track: &domain.TrackDTO{Track: domain.Track{
			ID:           "remote-1",
			Path:         domain.RemotePath("wy", "3439390722"),
			Availability: domain.AvailabilityRemote,
			Provider:     "wy",
			ExternalID:   "3439390722",
		}}},
		Logger: quietLogger(),
	})
	url, err = remote.ResolveTrackCover(context.Background(), "remote-1")
	require.NoError(t, err)
	assert.Equal(t, "/cover-cache/a.jpg", url)

	calls := waitForAttach(t, attacher)
	require.Len(t, calls, 1)
	assert.Equal(t, "3439390722", calls[0].externalID)
}

// TestCoverBackfillSkipsWhenNothingIsCached: a promotion can end before the image
// reaches the cache. The backfill then does nothing instead of writing an empty
// artwork key.
func TestCoverBackfillSkipsWhenNothingIsCached(t *testing.T) {
	attacher := &fakeCoverAttacher{attached: 1}
	service := NewService(Deps{
		CoverAssets:   fakeCoverAssets{},
		CoverAttacher: attacher,
		Logger:        quietLogger(),
	})

	service.backfillCover("wy", "3439390722")
	assert.Empty(t, attacher.snapshot())
}

// TestCoverBackfillSwallowsAnAttachFailure: the cover response already succeeded;
// a failing library write must not surface anywhere else.
func TestCoverBackfillSwallowsAnAttachFailure(t *testing.T) {
	attacher := &fakeCoverAttacher{err: assert.AnError}
	service := NewService(Deps{
		CoverAssets:   fakeCoverAssets{data: []byte("jpeg-bytes"), mime: "image/jpeg"},
		CoverAttacher: attacher,
		Logger:        quietLogger(),
	})

	assert.NotPanics(t, func() { service.backfillCover("wy", "3439390722") })
	assert.Len(t, attacher.snapshot(), 1)
}

// --- Startup sweep ----------------------------------------------------------
//
// The event-driven path never reaches a row that is already in the library, so
// the sweep walks every identity at once. These tests drive it directly (the
// launch delay is not what is under test).

// identityCoverAssets answers per identity, unlike the single-image fake above.
type identityCoverAssets struct {
	images map[string][]byte
	errFor map[string]error
}

func (f identityCoverAssets) AssetForIdentity(context.Context, string, string) (string, error) {
	return "", nil
}

func (f identityCoverAssets) RemoteForIdentity(context.Context, string, string) (string, error) {
	return "", nil
}

func (f identityCoverAssets) BytesForIdentity(_ context.Context, provider, externalID string) ([]byte, string, error) {
	key := provider + "/" + externalID
	if err := f.errFor[key]; err != nil {
		return nil, "", err
	}
	if data, ok := f.images[key]; ok {
		return data, "image/jpeg", nil
	}
	return nil, "", nil
}

// recordingCoverIndex stands in for the SQLite identity list.
type recordingCoverIndex struct {
	identities []domain.CatalogIdentity
	err        error
}

func (f recordingCoverIndex) TrackCoverIdentities(context.Context) ([]domain.CatalogIdentity, error) {
	return f.identities, f.err
}

func (f recordingCoverIndex) TracksAwaitingCover(context.Context, string, string) ([]string, error) {
	return nil, nil
}

func (f recordingCoverIndex) AttachCoverByIdentity(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

// TestBackfillCachedCoversAttachesWhatTheCacheHas: one pass fixes every identity
// whose image is cached and skips the rest without failing.
func TestBackfillCachedCoversAttachesWhatTheCacheHas(t *testing.T) {
	attacher := &fakeCoverAttacher{attached: 1}
	service := NewService(Deps{
		CoverAssets: identityCoverAssets{images: map[string][]byte{
			"wy/1": []byte("one"),
			"kg/3": []byte("three"),
		}},
		CoverAttacher: attacher,
		CoverIndex: recordingCoverIndex{identities: []domain.CatalogIdentity{
			{Provider: "wy", ExternalID: "1"},
			{Provider: "wy", ExternalID: "2"},
			{Provider: "kg", ExternalID: "3"},
		}},
		Logger: quietLogger(),
	})

	attached, err := service.BackfillCachedCovers(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, attached)

	calls := attacher.snapshot()
	require.Len(t, calls, 2)
	assert.Equal(t, []string{"1", "3"}, []string{calls[0].externalID, calls[1].externalID})
}

// TestBackfillCachedCoversContinuesAfterAFailure: one unreadable image must not
// end the pass; the rows after it are still fixed.
func TestBackfillCachedCoversContinuesAfterAFailure(t *testing.T) {
	attacher := &fakeCoverAttacher{attached: 1}
	service := NewService(Deps{
		CoverAssets: identityCoverAssets{
			images: map[string][]byte{"wy/2": []byte("two")},
			errFor: map[string]error{"wy/1": errors.New("image unreadable")},
		},
		CoverAttacher: attacher,
		CoverIndex: recordingCoverIndex{identities: []domain.CatalogIdentity{
			{Provider: "wy", ExternalID: "1"},
			{Provider: "wy", ExternalID: "2"},
		}},
		Logger: quietLogger(),
	})

	attached, err := service.BackfillCachedCovers(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, attached)
	calls := attacher.snapshot()
	require.Len(t, calls, 1)
	assert.Equal(t, "2", calls[0].externalID)
}

// TestBackfillCachedCoversStopsOnCancellation: shutdown ends the pass before the
// next write instead of leaving a goroutine behind.
func TestBackfillCachedCoversStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	attacher := &fakeCoverAttacher{attached: 1}
	service := NewService(Deps{
		CoverAssets:   identityCoverAssets{images: map[string][]byte{"wy/1": []byte("one")}},
		CoverAttacher: attacher,
		CoverIndex: recordingCoverIndex{identities: []domain.CatalogIdentity{
			{Provider: "wy", ExternalID: "1"},
		}},
		Logger: quietLogger(),
	})

	attached, err := service.BackfillCachedCovers(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, attached)
	assert.Empty(t, attacher.snapshot())
}

// TestStartCoverBackfillNeedsTheFullPipeline: a graph without the index (or the
// attacher) must launch nothing rather than panic in the background.
func TestStartCoverBackfillNeedsTheFullPipeline(t *testing.T) {
	service := NewService(Deps{CoverAssets: identityCoverAssets{}, Logger: quietLogger()})

	assert.NotPanics(t, func() {
		service.StartCoverBackfill(context.Background())
	})
}
