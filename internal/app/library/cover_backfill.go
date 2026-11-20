package library

import (
	"context"
	"fmt"
	"strings"

	"airmedy/internal/domain"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// SetTrackCoverIndex installs the identity-scoped cover lookup. Optional: a
// graph without it keeps the old behaviour (a row imported without a cover
// simply stays empty).
func (s *LibraryService) SetTrackCoverIndex(index domain.TrackCoverIndex) {
	s.trackCoverIndex = index
}

// AttachCoverByIdentity materialises cover bytes onto every local row that
// carries this remote identity but still has no artwork key, then announces the
// changed rows so open lists repaint.
//
// It runs when the cover cache reports it has the image for an identity
// (catalogue thumbnails, the info drawer, a warmed cover). A row promoted from
// the stream cache without embedded art therefore gains the cover the search
// page was showing, without a second download. The write only touches rows with
// an empty key, so it is safe to call on every cache hit and never replaces
// artwork extracted from a file.
func (s *LibraryService) AttachCoverByIdentity(ctx context.Context, provider, externalID string, data []byte, mime string) (int, error) {
	if s.trackCoverIndex == nil || s.artworkCache == nil || len(data) == 0 {
		return 0, nil
	}
	provider = domain.NormalizeProvider(provider)
	externalID = strings.TrimSpace(externalID)
	if provider == "" || externalID == "" {
		return 0, nil
	}

	pending, err := s.trackCoverIndex.TracksAwaitingCover(ctx, provider, externalID)
	if err != nil {
		return 0, fmt.Errorf("cover backfill: %w", err)
	}
	if len(pending) == 0 {
		return 0, nil
	}

	key, err := s.artworkCache.Save(ctx, data, mime)
	if err != nil {
		return 0, fmt.Errorf("cover backfill: save the image: %w", err)
	}
	if key == "" {
		return 0, nil
	}

	changed, err := s.trackCoverIndex.AttachCoverByIdentity(ctx, provider, externalID, key)
	if err != nil {
		return 0, fmt.Errorf("cover backfill: %w", err)
	}
	for _, id := range changed {
		track, err := s.trackRepo.GetByID(ctx, id)
		if err != nil {
			s.logger.Warn("cover backfill: cannot load the updated row", "track_id", id, "error", err)
			continue
		}
		if track == nil {
			continue
		}
		s.notifyTrackUpdated(track)
		if app := application.Get(); app != nil && app.Event != nil {
			app.Event.Emit("library:track-updated", track)
		}
	}
	return len(changed), nil
}
