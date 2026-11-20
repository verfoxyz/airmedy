package domain

import "context"

type ArtworkCache interface {
	Save(ctx context.Context, data []byte, mimeType string) (string, error) // Returns the path/key to the cached artwork
	GetPath(key string) string
	GetVariantPath(key string, variant string) string
	Exists(key string) bool
	CleanupOrphaned(ctx context.Context, activeKeys map[string]bool) error
}

// TrackArtworkStore records a materialised artwork key on one track row.
//
// It is deliberately narrower than TrackRepository: a streamed row gains its
// cover after import, and writing that one column must not rewrite the row the
// player is holding.
type TrackArtworkStore interface {
	SetTrackArtworkKey(ctx context.Context, trackID, artworkKey string) error
}

// TrackCoverIndex finds the local rows that carry a remote identity but still
// have no cover, and attaches one to them.
//
// It exists because a cover can arrive after the row was imported: a download
// with no embedded art is promoted while the cover cache is still empty, and the
// catalogue page later caches the image. The write is scoped to rows whose
// artwork_key is empty, so a cover extracted from a file always wins.
type TrackCoverIndex interface {
	// TracksAwaitingCover returns the ids of the rows with this identity and no
	// artwork key. An empty slice means there is nothing to backfill.
	TracksAwaitingCover(ctx context.Context, provider, externalID string) ([]string, error)
	// AttachCoverByIdentity sets artworkKey on every such row and on their
	// albums, returning the ids it changed. Rows that already have a key are
	// left untouched, which makes repeated calls harmless.
	AttachCoverByIdentity(ctx context.Context, provider, externalID, artworkKey string) ([]string, error)
	// TrackCoverIdentities lists every remote identity that still has a row
	// without a cover key, deduplicated. A startup sweep walks it once: a row
	// imported without embedded art never asks for its catalogue cover again,
	// so no event-driven path would ever reach it.
	TrackCoverIdentities(ctx context.Context) ([]CatalogIdentity, error)
}
