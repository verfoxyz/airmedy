package sqlite

import (
	"context"
	"fmt"
	"strings"
	"time"

	"airmedy/internal/domain"
)

// trackCoverRepository implements domain.TrackCoverIndex: attaching the cover a
// catalogue page already shows to the library rows imported without one.
//
// The lookup uses idx_tracks_provider_external, and every write is scoped to
// rows whose artwork_key is empty, so a cover extracted from the audio file is
// never replaced by a cached one.
type trackCoverRepository struct {
	db *DB
}

// NewTrackCoverRepository returns the identity-scoped cover backfill surface.
func NewTrackCoverRepository(db *DB) domain.TrackCoverIndex {
	return &trackCoverRepository{db: db}
}

func (r *trackCoverRepository) TracksAwaitingCover(ctx context.Context, provider, externalID string) ([]string, error) {
	provider, externalID = coverBackfillIdentity(provider, externalID)
	if provider == "" || externalID == "" {
		return nil, nil
	}
	var ids []string
	if err := r.db.Ext(ctx).SelectContext(ctx, &ids,
		`SELECT id FROM tracks
		  WHERE provider = ? AND external_id = ?
		    AND (artwork_key IS NULL OR artwork_key = '')
		  ORDER BY id`, provider, externalID); err != nil {
		return nil, fmt.Errorf("tracks awaiting a cover for %s/%s: %w", provider, externalID, err)
	}
	return ids, nil
}

func (r *trackCoverRepository) TrackCoverIdentities(ctx context.Context) ([]domain.CatalogIdentity, error) {
	type row struct {
		Provider   string `db:"provider"`
		ExternalID string `db:"external_id"`
	}
	var rows []row
	if err := r.db.Ext(ctx).SelectContext(ctx, &rows,
		`SELECT DISTINCT provider, external_id FROM tracks
		  WHERE provider <> '' AND external_id <> ''
		    AND (artwork_key IS NULL OR artwork_key = '')
		  ORDER BY provider, external_id`); err != nil {
		return nil, fmt.Errorf("list identities awaiting a cover: %w", err)
	}
	identities := make([]domain.CatalogIdentity, 0, len(rows))
	for _, item := range rows {
		identities = append(identities, domain.CatalogIdentity{
			Provider:   domain.NormalizeProvider(item.Provider),
			ExternalID: strings.TrimSpace(item.ExternalID),
		})
	}
	return identities, nil
}

func (r *trackCoverRepository) AttachCoverByIdentity(ctx context.Context, provider, externalID, artworkKey string) ([]string, error) {
	provider, externalID = coverBackfillIdentity(provider, externalID)
	artworkKey = strings.TrimSpace(artworkKey)
	if provider == "" || externalID == "" || artworkKey == "" {
		return nil, nil
	}

	var changed []string
	err := r.db.RunTx(ctx, func(ctx context.Context) error {
		ex := r.db.Ext(ctx)
		changed = changed[:0]
		if err := ex.SelectContext(ctx, &changed,
			`SELECT id FROM tracks
			  WHERE provider = ? AND external_id = ?
			    AND (artwork_key IS NULL OR artwork_key = '')
			  ORDER BY id`, provider, externalID); err != nil {
			return fmt.Errorf("collect tracks awaiting a cover for %s/%s: %w", provider, externalID, err)
		}
		if len(changed) == 0 {
			return nil
		}

		now := time.Now()
		if _, err := ex.ExecContext(ctx,
			`UPDATE tracks
			    SET artwork_key = ?, updated_at = ?
			  WHERE provider = ? AND external_id = ?
			    AND (artwork_key IS NULL OR artwork_key = '')`,
			artworkKey, now, provider, externalID); err != nil {
			return fmt.Errorf("attach the cover to the tracks of %s/%s: %w", provider, externalID, err)
		}
		// Album grids read albums.artwork_key, not the track column.
		if _, err := ex.ExecContext(ctx,
			`UPDATE albums
			    SET artwork_key = ?, updated_at = ?
			  WHERE (artwork_key IS NULL OR artwork_key = '')
			    AND id IN (SELECT album_id FROM tracks
			                WHERE provider = ? AND external_id = ? AND album_id IS NOT NULL)`,
			artworkKey, now, provider, externalID); err != nil {
			return fmt.Errorf("attach the cover to the albums of %s/%s: %w", provider, externalID, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return changed, nil
}

// coverBackfillIdentity normalises the pair the same way every other identity
// lookup does, so a raw provider name still matches the stored row.
func coverBackfillIdentity(provider, externalID string) (string, string) {
	return domain.NormalizeProvider(provider), strings.TrimSpace(externalID)
}
