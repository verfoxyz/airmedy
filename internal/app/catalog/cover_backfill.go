package catalog

import (
	"context"
	"fmt"
	"strings"
	"time"

	"airmedy/internal/domain"
)

// coverBackfillTimeout bounds one asynchronous backfill. It is generous compared
// to a cover request because nobody waits on it; a stuck write must eventually
// release the goroutine instead of leaking it.
const coverBackfillTimeout = 15 * time.Second

// coverBackfillStartupDelay leaves the first screen alone: the page issues its
// own cover requests right after launch, and the sweep must not compete with
// them for the database or the image disk.
const coverBackfillStartupDelay = 3 * time.Second

// coverBackfillInterval paces the startup sweep at five identities per second.
// The sweep walks a whole library once, so an unpaced loop would hold the SQLite
// writer and read hundreds of images back to back.
const coverBackfillInterval = 200 * time.Millisecond

// CoverArtworkAttacher gives local library rows the cover the catalogue page is
// showing. It is implemented by app/library, which owns library rows, the
// artwork cache and the repaint events.
type CoverArtworkAttacher interface {
	// AttachCoverByIdentity stores the image and records the resulting key on
	// every row with this identity that still has no cover. It returns how many
	// rows changed.
	AttachCoverByIdentity(ctx context.Context, provider, externalID string, data []byte, mime string) (int, error)
}

// attachCachedCover backfills the cover cache's image onto local rows that carry
// the same remote identity and have no artwork key yet.
//
// It runs after a cover was served, in the background: the image response must
// never wait on a database write, and a failure is only worth a warning because
// the next cache hit retries.
func (s *Service) attachCachedCover(provider, externalID string) {
	if s.coverAssets == nil || s.coverAttacher == nil {
		return
	}
	provider = domain.NormalizeProvider(provider)
	externalID = strings.TrimSpace(externalID)
	if provider == "" || externalID == "" {
		return
	}
	go s.backfillCover(provider, externalID)
}

func (s *Service) backfillCover(provider, externalID string) {
	ctx, cancel := context.WithTimeout(context.Background(), coverBackfillTimeout)
	defer cancel()

	if _, err := s.backfillOne(ctx, provider, externalID); err != nil {
		s.logger.Warn("cover: cannot attach the cached image",
			"provider", provider, "external_id", externalID, "error", err)
	}
}

// StartCoverBackfill schedules the one-time sweep over rows that were imported
// without a cover.
//
// The event-driven path only reaches an identity whose catalogue cover is
// requested again; an imported file never is, so a row that lost its cover stays
// blank forever without this pass. The sweep runs once per process, in the
// background, and the first call wins.
func (s *Service) StartCoverBackfill(ctx context.Context) {
	if s.coverIndex == nil || s.coverAssets == nil || s.coverAttacher == nil {
		return
	}
	if !s.coverBackfillOnce.CompareAndSwap(false, true) {
		return
	}
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(coverBackfillStartupDelay):
		}
		attached, err := s.BackfillCachedCovers(ctx)
		if err != nil {
			s.logger.Warn("cover: startup backfill failed", "error", err)
			return
		}
		s.logger.Info("cover: startup backfill finished", "tracks", attached)
	}()
}

// BackfillCachedCovers walks every identity that still has a row without a cover
// and attaches the image already cached for it.
//
// Each identity is one attempt: nothing cached is skipped, and a failure is a
// warning rather than a retry, because a timed-out image host must not keep the
// sweep alive. Cancellation stops between identities and returns what it did.
func (s *Service) BackfillCachedCovers(ctx context.Context) (int, error) {
	if s.coverIndex == nil || s.coverAssets == nil || s.coverAttacher == nil {
		return 0, nil
	}
	identities, err := s.coverIndex.TrackCoverIdentities(ctx)
	if err != nil {
		return 0, fmt.Errorf("list identities awaiting a cover: %w", err)
	}
	if len(identities) == 0 {
		return 0, nil
	}

	attached := 0
	ticker := time.NewTicker(coverBackfillInterval)
	defer ticker.Stop()
	for _, identity := range identities {
		select {
		case <-ctx.Done():
			return attached, nil
		case <-ticker.C:
		}
		count, err := s.backfillOne(ctx, identity.Provider, identity.ExternalID)
		if err != nil {
			s.logger.Warn("cover: startup backfill row failed",
				"provider", identity.Provider, "external_id", identity.ExternalID, "error", err)
			continue
		}
		attached += count
	}
	return attached, nil
}

// backfillOne reads the cached image for one identity and hands it to the
// library. Zero rows means nothing was cached or no row is waiting, both normal.
func (s *Service) backfillOne(ctx context.Context, provider, externalID string) (int, error) {
	data, mime, err := s.coverAssets.BytesForIdentity(ctx, provider, externalID)
	if err != nil {
		return 0, fmt.Errorf("read the cached image: %w", err)
	}
	if len(data) == 0 {
		return 0, nil
	}

	attached, err := s.coverAttacher.AttachCoverByIdentity(ctx, provider, externalID, data, mime)
	if err != nil {
		return 0, fmt.Errorf("attach the cached image: %w", err)
	}
	if attached > 0 {
		s.logger.Info("cover: attached to local track",
			"provider", provider, "external_id", externalID, "tracks", attached)
	}
	return attached, nil
}
