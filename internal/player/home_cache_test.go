package player

import (
	"testing"
	"time"

	"lilt/internal/qqmusic"
)

// Home and liked snapshots survive reopening and cache migration, including chart previews.
func TestHomeCacheRoundTripAndMigration(t *testing.T) {
	c := NewCache(t.TempDir(), 1<<24)
	at := time.Now().Truncate(time.Second)
	catalog := CachedHomeCatalog{Featured: []qqmusic.Playlist{{ID: 1}}, FeaturedAt: at, Charts: []CachedChart{{Playlist: qqmusic.Playlist{ID: 2}, Preview: []qqmusic.ChartLine{{First: "song"}}}}, ChartsAt: at}
	feed := CachedHomeFeed{Daily: []qqmusic.Track{{ID: 3}}, DailyAt: at, RecPlaylists: []qqmusic.Playlist{{ID: 4}}, RecPlaylistsAt: at, SongShelves: []qqmusic.SongShelf{{Tracks: []qqmusic.Track{{ID: 5}}}}, SongShelvesAt: at}
	if !c.KeepHomeCatalog(catalog) || !c.KeepHomeFeed(12, feed) || !c.KeepLikedIDs(12, []int64{3}) {
		t.Fatal("cache write failed")
	}
	c.Wait()
	if c.Size() == 0 {
		t.Fatal("home cache excluded from size")
	}
	target := NewCache(t.TempDir(), 1<<24)
	cleanup, err := c.CopyTo(target, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := target.LookupHomeCatalog()
	if !ok || len(got.Charts) != 1 || len(got.Charts[0].Preview) != 1 || got.Charts[0].Preview[0].First != "song" {
		t.Fatalf("chart preview lost: %+v", got)
	}
	f, ok := target.LookupHomeFeed(12)
	if !ok || len(f.Daily) != 1 || len(f.RecPlaylists) != 1 || len(f.SongShelves) != 1 || f.SongShelves[0].Tracks[0].ID != 5 {
		t.Fatalf("feed lost: %+v", f)
	}
	ids, _, ok := target.LookupLikedIDs(12)
	if !ok || len(ids) != 1 || ids[0] != 3 {
		t.Fatalf("liked IDs lost: %v", ids)
	}
	if err := cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.LookupHomeFeed(12); ok {
		t.Fatal("migration cleanup left home feed")
	}
	target.Clear()
	if _, ok := target.LookupHomeCatalog(); ok {
		t.Fatal("clear left home catalog")
	}
}
