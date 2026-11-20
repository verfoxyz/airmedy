package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"airmedy/internal/domain"

	"github.com/jmoiron/sqlx"
)

type trackRepository struct {
	db *DB
}

func NewTrackRepository(db *DB) domain.TrackRepository {
	return &trackRepository{db: db}
}

// newTrackRepository is the concrete constructor for callers that need a method
// outside the TrackRepository port (the artwork-key write).
func newTrackRepository(db *DB) *trackRepository {
	return &trackRepository{db: db}
}

func (r *trackRepository) GetByID(ctx context.Context, id string) (*domain.TrackDTO, error) {
	query := fmt.Sprintf(`SELECT %s FROM tracks t WHERE t.id = ?`, trackSelectFields)
	var track domain.Track
	err := r.db.Ext(ctx).GetContext(ctx, &track, query, id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get track by id: %w", err)
	}

	dto := &domain.TrackDTO{Track: track}
	if err := r.populateRelationships(ctx, dto); err != nil {
		return nil, err
	}

	return dto, nil
}

func (r *trackRepository) populateRelationships(ctx context.Context, dto *domain.TrackDTO) error {
	// Album
	if dto.AlbumID != "" {
		var album domain.Album
		err := r.db.Ext(ctx).GetContext(ctx, &album, "SELECT * FROM albums WHERE id = ?", dto.AlbumID)
		if err == nil {
			dto.Album = &album
		}
	}

	// Artists
	var artists []*domain.Artist
	err := r.db.Ext(ctx).SelectContext(ctx, &artists, `
		SELECT art.* FROM artists art
		JOIN track_artists ta ON art.id = ta.artist_id
		WHERE ta.track_id = ?
		ORDER BY ta.position
	`, dto.ID)
	if err == nil {
		dto.Artists = artists
	}

	// Album Artists
	var albumArtists []*domain.Artist
	err = r.db.Ext(ctx).SelectContext(ctx, &albumArtists, `
		SELECT art.* FROM artists art
		JOIN track_album_artists taa ON art.id = taa.artist_id
		WHERE taa.track_id = ?
		ORDER BY taa.position
	`, dto.ID)
	if err == nil {
		dto.AlbumArtists = albumArtists
	}

	// Genres
	var genres []*domain.Genre
	err = r.db.Ext(ctx).SelectContext(ctx, &genres, `
		SELECT g.* FROM genres g
		JOIN track_genres tg ON g.id = tg.genre_id
		WHERE tg.track_id = ?
		ORDER BY tg.position
	`, dto.ID)
	if err == nil {
		dto.Genres = genres
	}

	// Composers
	var composers []*domain.Composer
	err = r.db.Ext(ctx).SelectContext(ctx, &composers, `
		SELECT c.* FROM composers c
		JOIN track_composers tc ON c.id = tc.composer_id
		WHERE tc.track_id = ?
		ORDER BY tc.position
	`, dto.ID)
	if err == nil {
		dto.Composers = composers
	}

	return nil
}

func (r *trackRepository) GetByPath(ctx context.Context, path string) (*domain.TrackDTO, error) {
	query := fmt.Sprintf(`SELECT %s FROM tracks t WHERE t.path = ?`, trackSelectFields)
	var track domain.Track
	err := r.db.Ext(ctx).GetContext(ctx, &track, query, path)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get track by path: %w", err)
	}

	dto := &domain.TrackDTO{Track: track}
	if err := r.populateRelationships(ctx, dto); err != nil {
		return nil, err
	}

	return dto, nil
}

type trackRow struct {
	domain.Track
	AlbumTitle            sql.NullString `db:"album_title"`
	AlbumSortTitle        sql.NullString `db:"album_sort_title"`
	AlbumNormalizationKey sql.NullString `db:"album_normalization_key"`
	AlbumCopyright        sql.NullString `db:"album_copyright"`
	AlbumArtworkKey       sql.NullString `db:"album_artwork_key"`
	AlbumYear             sql.NullInt64  `db:"album_year"`
	AlbumCreatedAt        sql.NullTime   `db:"album_created_at"`
	AlbumUpdatedAt        sql.NullTime   `db:"album_updated_at"`
	ArtistNames           sql.NullString `db:"artist_names"`
	ArtistIDs             sql.NullString `db:"artist_ids"`
}

type trackArtistRelationRow struct {
	TrackID string `db:"track_id"`
	domain.Artist
}

type trackGenreRelationRow struct {
	TrackID string `db:"track_id"`
	domain.Genre
}

type trackComposerRelationRow struct {
	TrackID string `db:"track_id"`
	domain.Composer
}

func (r *trackRepository) GetByAlbumID(ctx context.Context, albumID string) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.album_id = ?
		GROUP BY t.id
		ORDER BY t.disc_number, t.track_number, t.sort_title
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, albumID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tracks by album id: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) GetByArtistID(ctx context.Context, artistID string) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.id IN (SELECT track_id FROM track_artists WHERE artist_id = ?)
		   OR t.id IN (SELECT track_id FROM track_album_artists WHERE artist_id = ?)
		   OR t.album_id IN (SELECT album_id FROM album_artists WHERE artist_id = ?)
		GROUP BY t.id
		ORDER BY t.year DESC, a.title, t.disc_number, t.track_number, t.sort_title
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, artistID, artistID, artistID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tracks by artist id: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) GetByGenreID(ctx context.Context, genreID string) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.id IN (SELECT track_id FROM track_genres WHERE genre_id = ?)
		GROUP BY t.id
		ORDER BY t.year DESC, a.title, t.disc_number, t.track_number, t.sort_title
		`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, genreID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tracks by genre id: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) GetByComposerID(ctx context.Context, composerID string) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.id IN (SELECT track_id FROM track_composers WHERE composer_id = ?)
		GROUP BY t.id
		ORDER BY t.year DESC, a.title, t.disc_number, t.track_number, t.sort_title
		`, trackSelectFields)

	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, composerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tracks by composer id: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) scanTrackRows(rows []trackRow) []*domain.TrackDTO {
	dtos := make([]*domain.TrackDTO, len(rows))
	for i, row := range rows {
		dtos[i] = &domain.TrackDTO{Track: row.Track}
		if row.AlbumTitle.Valid {
			dtos[i].Album = &domain.Album{
				ID:               row.AlbumID,
				Title:            row.AlbumTitle.String,
				SortTitle:        row.AlbumSortTitle.String,
				NormalizationKey: row.AlbumNormalizationKey.String,
				Copyright:        row.AlbumCopyright.String,
				ArtworkKey:       row.AlbumArtworkKey.String,
				Year:             int(row.AlbumYear.Int64),
				CreatedAt:        row.AlbumCreatedAt.Time,
				UpdatedAt:        row.AlbumUpdatedAt.Time,
			}
		}
		if row.ArtistNames.Valid && row.ArtistIDs.Valid {
			names := strings.Split(row.ArtistNames.String, "; ")
			ids := strings.Split(row.ArtistIDs.String, "; ")
			for j, name := range names {
				id := ""
				if j < len(ids) {
					id = ids[j]
				}
				dtos[i].Artists = append(dtos[i].Artists, &domain.Artist{ID: id, Name: name})
			}
		}
	}
	return dtos
}

// scanTrackRowsWithArtistArtwork enriches compact track-list queries with the
// full relation objects required by mobile-sync manifests.
func (r *trackRepository) scanTrackRowsWithArtistArtwork(ctx context.Context, rows []trackRow) ([]*domain.TrackDTO, error) {
	dtos := r.scanTrackRows(rows)
	if len(dtos) == 0 {
		return dtos, nil
	}

	dtosByID := make(map[string]*domain.TrackDTO, len(dtos))
	trackIDs := make([]string, 0, len(dtos))
	artistIDs := make([]string, 0)
	seenArtistIDs := make(map[string]struct{})
	for _, dto := range dtos {
		dtosByID[dto.ID] = dto
		trackIDs = append(trackIDs, dto.ID)
		for _, artist := range dto.Artists {
			if artist != nil && artist.ID != "" {
				if _, exists := seenArtistIDs[artist.ID]; !exists {
					seenArtistIDs[artist.ID] = struct{}{}
					artistIDs = append(artistIDs, artist.ID)
				}
			}
		}
	}

	trackIDsJSON, err := json.Marshal(trackIDs)
	if err != nil {
		return nil, fmt.Errorf("marshal track ids: %w", err)
	}

	if len(artistIDs) > 0 {
		artistIDsJSON, err := json.Marshal(artistIDs)
		if err != nil {
			return nil, fmt.Errorf("marshal track artist ids: %w", err)
		}
		var artists []*domain.Artist
		if err := r.db.Ext(ctx).SelectContext(ctx, &artists, `SELECT * FROM artists WHERE id IN (SELECT value FROM json_each(?))`, string(artistIDsJSON)); err != nil {
			return nil, fmt.Errorf("load track artists: %w", err)
		}
		artistsByID := make(map[string]*domain.Artist, len(artists))
		for _, artist := range artists {
			artistsByID[artist.ID] = artist
		}
		for _, dto := range dtos {
			for _, artist := range dto.Artists {
				if full, exists := artistsByID[artist.ID]; exists {
					*artist = *full
				}
			}
		}
	}

	var albumArtistRows []trackArtistRelationRow
	if err := r.db.Ext(ctx).SelectContext(ctx, &albumArtistRows, `
		SELECT taa.track_id, art.* FROM track_album_artists taa
		JOIN artists art ON art.id = taa.artist_id
		WHERE taa.track_id IN (SELECT value FROM json_each(?))
		ORDER BY taa.track_id, taa.position
	`, string(trackIDsJSON)); err != nil {
		return nil, fmt.Errorf("load track album artists: %w", err)
	}
	for _, row := range albumArtistRows {
		if dto := dtosByID[row.TrackID]; dto != nil {
			artist := row.Artist
			dto.AlbumArtists = append(dto.AlbumArtists, &artist)
		}
	}

	var genreRows []trackGenreRelationRow
	if err := r.db.Ext(ctx).SelectContext(ctx, &genreRows, `
		SELECT tg.track_id, g.id, g.name, COALESCE(g.normalization_key, '') AS normalization_key FROM track_genres tg
		JOIN genres g ON g.id = tg.genre_id
		WHERE tg.track_id IN (SELECT value FROM json_each(?))
		ORDER BY tg.track_id, tg.position
	`, string(trackIDsJSON)); err != nil {
		return nil, fmt.Errorf("load track genres: %w", err)
	}
	for _, row := range genreRows {
		if dto := dtosByID[row.TrackID]; dto != nil {
			genre := row.Genre
			dto.Genres = append(dto.Genres, &genre)
		}
	}

	var composerRows []trackComposerRelationRow
	if err := r.db.Ext(ctx).SelectContext(ctx, &composerRows, `
		SELECT tc.track_id, c.id, c.name, COALESCE(c.normalization_key, '') AS normalization_key FROM track_composers tc
		JOIN composers c ON c.id = tc.composer_id
		WHERE tc.track_id IN (SELECT value FROM json_each(?))
		ORDER BY tc.track_id, tc.position
	`, string(trackIDsJSON)); err != nil {
		return nil, fmt.Errorf("load track composers: %w", err)
	}
	for _, row := range composerRows {
		if dto := dtosByID[row.TrackID]; dto != nil {
			composer := row.Composer
			dto.Composers = append(dto.Composers, &composer)
		}
	}
	return dtos, nil
}

func (r *trackRepository) GetByPathPrefix(ctx context.Context, prefix string) ([]*domain.TrackDTO, error) {
	// An empty prefix turns "path LIKE ? || '%'" into "LIKE '%'", which matches
	// every row — including virtual remote:// tracks that must never be treated
	// as files inside a scanned root. Refuse instead of returning the library.
	if prefix == "" {
		return nil, nil
	}
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.path LIKE ? || '%%'
		GROUP BY t.id
		ORDER BY t.sort_title
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, prefix)
	if err != nil {
		return nil, fmt.Errorf("failed to get tracks by path prefix: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) AlbumArtistIDsByPathPrefix(ctx context.Context, prefix string) ([]string, error) {
	var ids []string
	err := r.db.Ext(ctx).SelectContext(ctx, &ids, `
		SELECT DISTINCT taa.artist_id
		FROM tracks t
		JOIN track_album_artists taa ON t.id = taa.track_id
		WHERE t.path LIKE ? || '%'
	`, prefix)
	if err != nil {
		return nil, fmt.Errorf("failed to get album artist ids by path prefix: %w", err)
	}
	return ids, nil
}

func (r *trackRepository) Count(ctx context.Context) (int, error) {
	var count int
	err := r.db.Ext(ctx).GetContext(ctx, &count, "SELECT COUNT(*) FROM tracks")
	if err != nil {
		return 0, fmt.Errorf("failed to count tracks: %w", err)
	}
	return count, nil
}

func (r *trackRepository) GetPaginated(ctx context.Context, offset, limit int) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		GROUP BY t.id
		ORDER BY t.sort_title
		LIMIT ? OFFSET ?
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get paginated tracks: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) GetByIDs(ctx context.Context, ids []string) ([]*domain.TrackDTO, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	// Pass ids as a single JSON array + json_each instead of one placeholder per id:
	// SQLite caps bound variables per statement (default 999), which a 50k-track
	// library blows past; this also avoids one query per chunk of ids.
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal track ids: %w", err)
	}
	q := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.id IN (SELECT value FROM json_each(?))
		GROUP BY t.id
	`, trackSelectFields)
	var rows []trackRow
	if err := r.db.Ext(ctx).SelectContext(ctx, &rows, q, string(idsJSON)); err != nil {
		return nil, fmt.Errorf("failed to get tracks by ids: %w", err)
	}
	// Reorder to match input order (IN clause doesn't preserve order)
	fetched, err := r.scanTrackRowsWithArtistArtwork(ctx, rows)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*domain.TrackDTO, len(fetched))
	for _, t := range fetched {
		byID[t.ID] = t
	}
	ordered := make([]*domain.TrackDTO, 0, len(ids))
	for _, id := range ids {
		if t, ok := byID[id]; ok {
			ordered = append(ordered, t)
		}
	}
	return ordered, nil
}

func (r *trackRepository) GetAll(ctx context.Context) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		GROUP BY t.id
		ORDER BY t.sort_title
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get all tracks: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) FindPlayableByDuration(ctx context.Context, minDuration, maxDuration int) ([]*domain.TrackDTO, error) {
	if minDuration > maxDuration {
		minDuration, maxDuration = maxDuration, minDuration
	}
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE COALESCE(NULLIF(t.availability, ''), 'ready') = 'ready'
		  AND t.path NOT LIKE 'remote://%%'
		  AND t.duration BETWEEN ? AND ?
		GROUP BY t.id
		ORDER BY t.duration
		LIMIT 2000
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, minDuration, maxDuration)
	if err != nil {
		return nil, fmt.Errorf("failed to find candidates by duration: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) GetFavorites(ctx context.Context) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.is_favorite = 1
		GROUP BY t.id
		ORDER BY t.sort_title
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get favorite tracks: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) ToggleFavorite(ctx context.Context, id string) (bool, error) {
	_, err := r.db.Ext(ctx).ExecContext(ctx,
		"UPDATE tracks SET is_favorite = NOT is_favorite, updated_at = ? WHERE id = ?",
		time.Now(), id,
	)
	if err != nil {
		return false, fmt.Errorf("failed to toggle favorite: %w", err)
	}
	var val bool
	err = r.db.Ext(ctx).GetContext(ctx, &val, "SELECT is_favorite FROM tracks WHERE id = ?", id)
	if err != nil {
		return false, fmt.Errorf("failed to read favorite state: %w", err)
	}
	return val, nil
}

func (r *trackRepository) SetFavorite(ctx context.Context, id string, favorite bool) error {
	result, err := r.db.Ext(ctx).ExecContext(ctx, "UPDATE tracks SET is_favorite = ?, updated_at = ? WHERE id = ?", favorite, time.Now(), id)
	if err != nil {
		return fmt.Errorf("set favorite: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check favorite update: %w", err)
	}
	if changed == 0 {
		return fmt.Errorf("track not found: %s", id)
	}
	return nil
}

func (r *trackRepository) IncrementPlayCount(ctx context.Context, id string) error {
	_, err := r.db.Ext(ctx).ExecContext(ctx,
		"UPDATE tracks SET play_count = play_count + 1, updated_at = ? WHERE id = ?",
		time.Now(), id,
	)
	if err != nil {
		return fmt.Errorf("failed to increment play count: %w", err)
	}
	return nil
}

func (r *trackRepository) GetMostListened(ctx context.Context, limit int) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.play_count > 0
		GROUP BY t.id
		ORDER BY t.play_count DESC
		LIMIT ?
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get most listened tracks: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) GetLeastListened(ctx context.Context, limit int) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		GROUP BY t.id
		ORDER BY t.play_count ASC, t.updated_at ASC
		LIMIT ?
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get least listened tracks: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) GetRecentlyPlayed(ctx context.Context, limit int) ([]*domain.TrackDTO, error) {
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.play_count > 0
		GROUP BY t.id
		ORDER BY t.updated_at DESC
		LIMIT ?
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get recently played tracks: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

func (r *trackRepository) GetRecentlyAdded(ctx context.Context, limit int) ([]*domain.TrackDTO, error) {
	// A remote row is only "recently added" once it earned its place: it was
	// played, or a complete stream cache exists for it. Registering a Last.fm
	// playlist's rows for playback must not flood the list with unplayed shells.
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		WHERE t.path NOT LIKE 'remote://%%'
		   OR t.play_count > 0
		   OR EXISTS (
		        SELECT 1 FROM stream_cache sc
		        WHERE sc.provider = t.provider
		          AND sc.external_id = t.external_id
		          AND sc.complete = 1
		   )
		GROUP BY t.id
		ORDER BY t.created_at DESC
		LIMIT ?
	`, trackSelectFields)
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get recently added tracks: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

// GetByRules evaluates a smart playlist. whereSQL/args are produced by
// playlist.BuildWhereClause and orderBySQL by playlist.OrderBySQL, both of
// which allowlist every field/operator/order value before they reach this
// query — whereSQL and orderBySQL are trusted, not raw user input.
//
// track_features is joined (aliased tf) so rules can reference mood fields
// like tf.energy/tf.danceability; it's a 1:1 join on the track's PK so it
// never duplicates rows. A rule comparing against a NULL tf.energy/
// tf.danceability (track not yet mood-analyzed) naturally evaluates to
// unknown and is excluded by the WHERE clause — no explicit NULL guard needed.
func (r *trackRepository) GetByRules(ctx context.Context, whereSQL string, args []any, limit int, orderBySQL string) ([]*domain.TrackDTO, error) {
	if orderBySQL == "" {
		orderBySQL = "t.sort_title"
	}
	query := fmt.Sprintf(`
		SELECT %s, a.title AS album_title, a.sort_title AS album_sort_title, a.normalization_key AS album_normalization_key, a.copyright AS album_copyright, a.artwork_key AS album_artwork_key, a.year AS album_year, a.created_at AS album_created_at, a.updated_at AS album_updated_at,
		       GROUP_CONCAT(art.name, '; ') AS artist_names,
		       GROUP_CONCAT(art.id, '; ') AS artist_ids
		FROM tracks t
		LEFT JOIN albums a ON t.album_id = a.id
		LEFT JOIN track_artists ta ON t.id = ta.track_id
		LEFT JOIN artists art ON ta.artist_id = art.id
		LEFT JOIN track_features tf ON tf.track_id = t.id
		WHERE %s
		GROUP BY t.id
		ORDER BY %s
	`, trackSelectFields, whereSQL, orderBySQL)
	queryArgs := args
	if limit > 0 {
		query += " LIMIT ?"
		queryArgs = append(append([]any{}, args...), limit)
	}
	var rows []trackRow
	err := r.db.Ext(ctx).SelectContext(ctx, &rows, query, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("failed to get tracks by rules: %w", err)
	}
	return r.scanTrackRowsWithArtistArtwork(ctx, rows)
}

type trackDB struct {
	domain.Track
	AlbumID sql.NullString `db:"album_id"`

	// trackDB is flattened by sqlx one level deep, and it resolves a named
	// parameter by the STRUCT field name, not by the inner `db` tag. These
	// aliases give the remote-track columns the names the statements use.
	Availability sql.NullString `db:"availability"`
	Provider     sql.NullString `db:"provider"`
	ExternalID   sql.NullString `db:"external_id"`
}

// newTrackDB flattens a domain.Track into the sqlx struct, mapping the remote
// identity columns explicitly so an empty value is stored as ” rather than
// NULL (the columns are NOT NULL DEFAULT ”). Availability is normalised to
// "ready" on write because an empty string has always meant ready in the domain
// but string-comparing SQL filters used to miss it.
func newTrackDB(track *domain.Track) trackDB {
	// Empty availability has always meant "ready" (domain.Track.IsRemote), but
	// storing it as a literal empty string made string-comparing SQL filters miss
	// imported rows. Normalise at the write boundary so no new empty rows appear.
	availability := track.Availability
	if availability == "" {
		availability = domain.AvailabilityReady
	}
	return trackDB{
		Track:        *track,
		AlbumID:      toNullString(track.AlbumID),
		Availability: sql.NullString{String: availability, Valid: true},
		Provider:     sql.NullString{String: track.Provider, Valid: true},
		ExternalID:   sql.NullString{String: track.ExternalID, Valid: true},
	}
}

func (r *trackRepository) Save(ctx context.Context, track *domain.Track) error {
	now := time.Now()
	if track.CreatedAt.IsZero() {
		track.CreatedAt = now
	}
	track.UpdatedAt = now

	dbTrack := newTrackDB(track)

	query := `
		INSERT INTO tracks (
			id, path, title, sort_title,
			album_id, year, track_number, total_tracks, disc_number, total_discs,
			duration, bitrate, sample_rate, format, bit_depth, codec, artwork_key,
			raw_artist_names, raw_album_artist_names, raw_album_name, raw_genre_names, raw_composer_names,
			copyright, bpm, label, isrc, play_count, other_metadata, file_size, is_favorite, mtime, created_at, updated_at,
			availability, provider, external_id
		) VALUES (
			:id, :path, :title, :sort_title,
			:album_id, :year, :track_number, :total_tracks, :disc_number, :total_discs,
			:duration, :bitrate, :sample_rate, :format, :bit_depth, :codec, :artwork_key,
			:raw_artist_names, :raw_album_artist_names, :raw_album_name, :raw_genre_names, :raw_composer_names,
			:copyright, :bpm, :label, :isrc, :play_count, :other_metadata, :file_size, :is_favorite, :mtime, :created_at, :updated_at,
			:availability, :provider, :external_id
		)`

	// Expand the named parameters against the flattened struct instead of
	// relying on NamedExecContext: trackDB embeds domain.Track, and the
	// flattened lookup does not see the alias fields (see trackDB).
	expanded, args, err := sqlx.Named(query, dbTrack)
	if err != nil {
		return fmt.Errorf("failed to expand save track query: %w", err)
	}
	if _, err := r.db.Ext(ctx).ExecContext(ctx, r.db.Rebind(expanded), args...); err != nil {
		return fmt.Errorf("failed to save track: %w", err)
	}
	return nil
}

func (r *trackRepository) Upsert(ctx context.Context, track *domain.Track) error {
	now := time.Now()
	if track.CreatedAt.IsZero() {
		track.CreatedAt = now
	}
	track.UpdatedAt = now

	dbTrack := newTrackDB(track)

	query := `
		INSERT INTO tracks (
			id, path, title, sort_title,
			album_id, year, track_number, total_tracks, disc_number, total_discs,
			duration, bitrate, sample_rate, format, bit_depth, codec, artwork_key,
			raw_artist_names, raw_album_artist_names, raw_album_name, raw_genre_names, raw_composer_names,
			copyright, bpm, label, isrc, play_count, other_metadata, file_size, is_favorite, mtime, created_at, updated_at,
			availability, provider, external_id
		) VALUES (
			:id, :path, :title, :sort_title,
			:album_id, :year, :track_number, :total_tracks, :disc_number, :total_discs,
			:duration, :bitrate, :sample_rate, :format, :bit_depth, :codec, :artwork_key,
			:raw_artist_names, :raw_album_artist_names, :raw_album_name, :raw_genre_names, :raw_composer_names,
			:copyright, :bpm, :label, :isrc, :play_count, :other_metadata, :file_size, :is_favorite, :mtime, :created_at, :updated_at,
			:availability, :provider, :external_id
		) ON CONFLICT(path) DO UPDATE SET
			title = excluded.title,
			sort_title = excluded.sort_title,
			album_id = excluded.album_id,
			year = excluded.year,
			track_number = excluded.track_number,
			total_tracks = excluded.total_tracks,
			disc_number = excluded.disc_number,
			total_discs = excluded.total_discs,
			duration = excluded.duration,
			bitrate = excluded.bitrate,
			sample_rate = excluded.sample_rate,
			format = excluded.format,
			bit_depth = excluded.bit_depth,
			codec = excluded.codec,
			-- An empty scan value (a file with no embedded art) must not erase a
			-- cover already attached — e.g. one backfilled from the cover cache.
			-- Removing a cover is a separate, explicit operation.
			artwork_key = COALESCE(NULLIF(excluded.artwork_key, ''), artwork_key),
			raw_artist_names = excluded.raw_artist_names,
			raw_album_artist_names = excluded.raw_album_artist_names,
			raw_album_name = excluded.raw_album_name,
			raw_genre_names = excluded.raw_genre_names,
			raw_composer_names = excluded.raw_composer_names,
			copyright = excluded.copyright,
			bpm = excluded.bpm,
			label = excluded.label,
			isrc = excluded.isrc,
			other_metadata = excluded.other_metadata,
			file_size = excluded.file_size,
			mtime = excluded.mtime,
			updated_at = excluded.updated_at,
			-- Availability follows the row (a re-import of a downloaded file
			-- keeps it 'ready'), but the remote identity is never overwritten.
			-- An ordinary rescan imports a Track without Provider/ExternalID,
			-- and blanking those would lose the dedup key of a downloaded
			-- track; provider/external_id are kept after download precisely so
			-- a second download can find this row, see the remote-track design notes.
			-- CAUTION for future edits. sqlx scans this string for named
			-- bindings even inside comments, so never write a colon followed
			-- by a non-word character anywhere below, prose included.
			availability = CASE
				WHEN excluded.availability = '' THEN tracks.availability
				ELSE excluded.availability
			END,
			provider = COALESCE(NULLIF(excluded.provider, ''), tracks.provider),
			external_id = COALESCE(NULLIF(excluded.external_id, ''), tracks.external_id)
	`

	expanded, args, err := sqlx.Named(query, dbTrack)
	if err != nil {
		return fmt.Errorf("failed to expand upsert track query: %w", err)
	}
	if _, err := r.db.Ext(ctx).ExecContext(ctx, r.db.Rebind(expanded), args...); err != nil {
		return fmt.Errorf("failed to upsert track: %w", err)
	}
	return nil
}

func (r *trackRepository) SetArtists(ctx context.Context, trackID string, artistIDs []string) error {
	return r.setJunction(ctx, "track_artists", "track_id", "artist_id", trackID, artistIDs)
}

func (r *trackRepository) SetAlbumArtists(ctx context.Context, trackID string, artistIDs []string) error {
	return r.setJunction(ctx, "track_album_artists", "track_id", "artist_id", trackID, artistIDs)
}

func (r *trackRepository) SetGenres(ctx context.Context, trackID string, genreIDs []string) error {
	return r.setJunction(ctx, "track_genres", "track_id", "genre_id", trackID, genreIDs)
}

func (r *trackRepository) SetComposers(ctx context.Context, trackID string, composerIDs []string) error {
	return r.setJunction(ctx, "track_composers", "track_id", "composer_id", trackID, composerIDs)
}

func (r *trackRepository) setJunction(ctx context.Context, table, idCol, valCol, id string, vals []string) error {
	return r.db.RunTx(ctx, func(ctx context.Context) error {
		ex := r.db.Ext(ctx)

		_, err := ex.ExecContext(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s = ?", table, idCol), id)
		if err != nil {
			return err
		}

		for i, val := range vals {
			_, err = ex.ExecContext(ctx, fmt.Sprintf("INSERT INTO %s (%s, %s, position) VALUES (?, ?, ?)", table, idCol, valCol), id, val, i)
			if err != nil {
				return err
			}
		}

		return nil
	})
}

func toNullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: s, Valid: true}
}

func (r *trackRepository) Delete(ctx context.Context, id string) error {
	_, err := r.db.Ext(ctx).ExecContext(ctx, "DELETE FROM tracks WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("failed to delete track: %w", err)
	}
	return nil
}

func (r *trackRepository) DeleteByPathPrefix(ctx context.Context, prefix string) error {
	if prefix == "" {
		return fmt.Errorf("delete tracks by path prefix: empty prefix would delete the whole library")
	}
	_, err := r.db.Ext(ctx).ExecContext(ctx, "DELETE FROM tracks WHERE path LIKE ? || '%'", prefix)
	if err != nil {
		return fmt.Errorf("failed to delete tracks by path prefix: %w", err)
	}
	return nil
}

// SetTrackArtworkKey records the artwork cache key on one row. A streamed track
// has no file to re-import, so its cover arrives this way once the image is in
// the artwork cache; the rest of the row is untouched.
func (r *trackRepository) SetTrackArtworkKey(ctx context.Context, trackID, artworkKey string) error {
	if strings.TrimSpace(trackID) == "" {
		return fmt.Errorf("set track artwork: empty track id")
	}
	if _, err := r.db.Ext(ctx).ExecContext(ctx,
		"UPDATE tracks SET artwork_key = ?, updated_at = ? WHERE id = ?",
		artworkKey, time.Now(), trackID,
	); err != nil {
		return fmt.Errorf("failed to set artwork key for %s: %w", trackID, err)
	}
	return nil
}

func (r *trackRepository) GetAllArtworkKeys(ctx context.Context) ([]string, error) {
	query := `
		SELECT DISTINCT artwork_key FROM tracks WHERE artwork_key IS NOT NULL AND artwork_key != ''
		UNION
		SELECT DISTINCT artwork_key FROM albums WHERE artwork_key IS NOT NULL AND artwork_key != ''
	`
	var keys []string
	err := r.db.Ext(ctx).SelectContext(ctx, &keys, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get all artwork keys: %w", err)
	}
	return keys, nil
}
