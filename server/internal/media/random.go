package media

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

const (
	defaultRandomCount = 30
	maxRandomCount     = 100
)

// Random returns count media starting at offset in a shuffled order that only
// the seed decides: asking again with the same seed continues the same order,
// so a slideshow shows every media once per cycle and can go back. total is
// the length of the cycle. The filters are those of List, except that the
// trash and the duplicates are never offered; only media that are ready are,
// because a slideshow needs their previews.
//
// The order is made by shuffling all the ids, which costs a pass over the
// matching rows, kept short by a covering index (65 ms for 100 000 media).
func (l *Library) Random(userID string, p ListParams, seed int64, offset, count int) ([]Media, int, error) {
	if offset < 0 {
		return nil, 0, invalid("offset must not be negative")
	}
	if count <= 0 {
		count = defaultRandomCount
	}
	count = min(count, maxRandomCount)
	p.Trash, p.Duplicates = false, false
	where, args, err := listFilters(userID, p)
	if err != nil {
		return nil, 0, err
	}
	// INDEXED BY: without statistics, which the server never gathers, SQLite
	// would read the table rows instead. It is safe because the query always
	// implies the condition of the partial index.
	rows, err := l.db.Query(`SELECT id FROM media INDEXED BY media_slideshow WHERE `+
		strings.Join(append(where, "status = 'ready'"), " AND ")+
		` ORDER BY id`, args...) // sorted, so that the same library always shuffles the same way
	if err != nil {
		return nil, 0, fmt.Errorf("list media for the slideshow: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, 0, fmt.Errorf("read media id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("list media for the slideshow: %w", err)
	}
	rand.New(rand.NewPCG(uint64(seed), 0)).Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })

	if offset >= len(ids) {
		return nil, len(ids), nil
	}
	page := ids[offset:min(offset+count, len(ids))]
	byID, err := l.mediaByID(userID, page)
	if err != nil {
		return nil, 0, err
	}
	items := make([]Media, 0, len(page))
	for _, id := range page {
		if m, ok := byID[id]; ok { // gone since the ids were listed: skip it
			items = append(items, m)
		}
	}
	return items, len(ids), nil
}

// mediaByID reads several media of a user at once. The "+" in front of user_id
// makes SQLite look the ids up, instead of walking through all the media of the
// user to find them, as it does when it has no statistics.
func (l *Library) mediaByID(userID string, ids []string) (map[string]Media, error) {
	rows, err := l.db.Query(`SELECT `+mediaColumns+` FROM media WHERE +user_id = ? AND id IN (`+placeholders(len(ids))+`)`,
		append([]any{userID}, anys(ids)...)...)
	if err != nil {
		return nil, fmt.Errorf("read media: %w", err)
	}
	defer rows.Close()
	found := make(map[string]Media, len(ids))
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, fmt.Errorf("read media: %w", err)
		}
		found[m.ID] = m
	}
	return found, rows.Err()
}
