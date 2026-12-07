package player

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"lilt/internal/qqmusic"
)

const (
	coversSubdir    = "covers"
	lyricsSubdir    = "lyrics"
	playlistsSubdir = "playlists"
	purchasedSubdir = "purchased"
	homeSubdir      = "home"
	coverExt        = ".img"
	lyricExt        = ".json"
	playlistExt     = ".json"
	purchasedExt    = ".json"
	homeExt         = ".json"
)

// CachedChart preserves preview tracks, which Playlist deliberately omits from JSON.
type CachedChart struct {
	Playlist qqmusic.Playlist    `json:"playlist"`
	Preview  []qqmusic.ChartLine `json:"preview,omitempty"`
}

type CachedHomeCatalog struct {
	Featured   []qqmusic.Playlist
	FeaturedAt time.Time
	Charts     []CachedChart
	ChartsAt   time.Time
}

type CachedHomeFeed struct {
	Daily          []qqmusic.Track
	DailyAt        time.Time
	RecPlaylists   []qqmusic.Playlist
	RecPlaylistsAt time.Time
	SongShelves    []qqmusic.SongShelf
	SongShelvesAt  time.Time
}

type cachedLikedIDs struct {
	IDs      []int64
	CachedAt time.Time
}

func (c *Cache) lookupJSON(path string, target any) bool {
	data, mod, err := readFileWithModTime(path)
	if err != nil || json.Unmarshal(data, target) != nil {
		return false
	}
	touchLRU(path, mod)
	return true
}

func (c *Cache) keepJSON(path string, value any) bool {
	data, err := json.Marshal(value)
	if err != nil {
		return false
	}
	path, ok := c.writeAsset(path, data)
	if ok {
		c.schedulePrune(path, int64(len(data)))
	}
	return ok
}

func (c *Cache) homeFeedPath(uid int64) string {
	name := "guest"
	if uid > 0 {
		name = "user-" + strconv.FormatInt(uid, 10)
	}
	return filepath.Join(c.dir, homeSubdir, name+homeExt)
}

func (c *Cache) LookupHomeCatalog() (v CachedHomeCatalog, ok bool) {
	if c != nil {
		ok = c.lookupJSON(filepath.Join(c.dir, homeSubdir, "catalog"+homeExt), &v)
	}
	return
}
func (c *Cache) KeepHomeCatalog(v CachedHomeCatalog) bool {
	return c != nil && c.keepJSON(filepath.Join(c.dir, homeSubdir, "catalog"+homeExt), v)
}
func (c *Cache) LookupHomeFeed(uid int64) (v CachedHomeFeed, ok bool) {
	if c != nil && uid >= 0 {
		ok = c.lookupJSON(c.homeFeedPath(uid), &v)
	}
	return
}
func (c *Cache) KeepHomeFeed(uid int64, v CachedHomeFeed) bool {
	return c != nil && uid >= 0 && c.keepJSON(c.homeFeedPath(uid), v)
}
func (c *Cache) likedIDsPath(uid int64) string {
	return filepath.Join(c.dir, playlistsSubdir, "liked-"+strconv.FormatInt(uid, 10)+playlistExt)
}
func (c *Cache) LookupLikedIDs(uid int64) ([]int64, time.Time, bool) {
	var v cachedLikedIDs
	if c == nil || uid <= 0 || !c.lookupJSON(c.likedIDsPath(uid), &v) {
		return nil, time.Time{}, false
	}
	return v.IDs, v.CachedAt, true
}
func (c *Cache) KeepLikedIDs(uid int64, ids []int64) bool {
	return c != nil && uid > 0 && c.keepJSON(c.likedIDsPath(uid), cachedLikedIDs{IDs: ids, CachedAt: time.Now()})
}

// CachedLyrics holds a track's raw lyric payloads kept on disk.
type CachedLyrics struct {
	LRC         string `json:"lrc,omitempty"`
	Translation string `json:"translation,omitempty"`
	Timed       string `json:"timed,omitempty"`
}

// CachedPlaylist holds a playlist detail snapshot and when it was fetched.
type CachedPlaylist struct {
	Playlist qqmusic.Playlist `json:"playlist"`
	CachedAt time.Time        `json:"cachedAt"`
}

// CachedUserPlaylists holds a user's made and saved playlist lists.
type CachedUserPlaylists struct {
	Made     []qqmusic.Playlist `json:"made,omitempty"`
	Saved    []qqmusic.Playlist `json:"saved,omitempty"`
	CachedAt time.Time          `json:"cachedAt"`
}

// CachedPurchasedSongs holds an account's cached purchased single tracks.
type CachedPurchasedSongs struct {
	Songs    []qqmusic.Track `json:"songs,omitempty"`
	More     bool            `json:"more,omitempty"`
	CachedAt time.Time       `json:"cachedAt"`
}

// CachedPurchasedAlbums holds an account's cached purchased albums.
type CachedPurchasedAlbums struct {
	Albums   []qqmusic.AlbumProfile `json:"albums,omitempty"`
	More     bool                   `json:"more,omitempty"`
	CachedAt time.Time              `json:"cachedAt"`
}

// Cache keeps the songs, covers, lyrics, playlists and purchased music on disk,
// so that they load and play at once, and without the network: songs as
// <id>-<level>.mp3 or .flac with <id>-<level>.json, covers under
// covers/<hash>.img, lyrics under lyrics/<id>.json, playlists under
// playlists/<id>.json, and purchased lists under purchased/*.json. Once they
// take more than the limit, those used longest ago go first.
const (
	lruTouchInterval  = 10 * time.Minute
	partSweepInterval = 10 * time.Minute
	pruneInterval     = time.Minute
	minPruneBatch     = 1 << 20
	maxPruneBatch     = 16 << 20
)

type Cache struct {
	dir string

	mu           sync.Mutex
	limit        int64 // in bytes; 0 keeps nothing
	pendingBytes int64
	lastPrune    time.Time
	lastDropPart time.Time
	pruneActive  bool
	pruneAgain   bool
	pruneKeep    string
	pruneDone    chan struct{}
	pruneMu      sync.Mutex
}

// NewCache returns a cache in dir of limit bytes.
func NewCache(dir string, limit int64) *Cache {
	return &Cache{dir: dir, limit: limit}
}

// Directory returns the directory owned by this cache instance.
func (c *Cache) Directory() string { return c.dir }

// SetLimit changes how much the cache may take, and drops what is over.
func (c *Cache) SetLimit(limit int64) {
	c.mu.Lock()
	c.limit = limit
	c.mu.Unlock()
	c.prune("")
}

func cacheKey(id int64, level string) string { return fmt.Sprintf("%d-%s", id, level) }

func coverCacheKey(url string) string {
	sum := sha256.Sum256([]byte(url))
	return hex.EncodeToString(sum[:])
}

func (c *Cache) coverPath(url string) string {
	return filepath.Join(c.dir, coversSubdir, coverCacheKey(url)+coverExt)
}

func (c *Cache) lyricPath(id int64) string {
	return filepath.Join(c.dir, lyricsSubdir, strconv.FormatInt(id, 10)+lyricExt)
}

func (c *Cache) playlistPath(id int64) string {
	return filepath.Join(c.dir, playlistsSubdir, strconv.FormatInt(id, 10)+playlistExt)
}

func (c *Cache) userPlaylistsPath(uid int64) string {
	return filepath.Join(c.dir, playlistsSubdir, "user-"+strconv.FormatInt(uid, 10)+playlistExt)
}

func (c *Cache) purchasedSongsPath(uid int64) string {
	return filepath.Join(c.dir, purchasedSubdir, "songs-"+strconv.FormatInt(uid, 10)+purchasedExt)
}

func (c *Cache) purchasedAlbumsPath(uid int64) string {
	return filepath.Join(c.dir, purchasedSubdir, "albums-"+strconv.FormatInt(uid, 10)+purchasedExt)
}

func (c *Cache) currentLimit() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.limit
}

// keepable reports whether a song of level and type ext may be kept: they
// name its file, so only those known, which keep it in the cache's folder.
func keepable(level, ext string) bool {
	return slices.Contains(qqmusic.Levels, level) && (ext == "mp3" || ext == "flac")
}

// lookup returns a song kept at level or a better one, open to read, with
// its stream.
func (c *Cache) lookup(id int64, level string) (*download, *qqmusic.Stream, bool) {
	if c == nil {
		return nil, nil, false
	}
	at := max(slices.Index(qqmusic.Levels, level), 0)
	for _, lv := range qqmusic.Levels[at:] {
		key := cacheKey(id, lv)
		meta, err := os.ReadFile(filepath.Join(c.dir, key+".json"))
		if err != nil {
			continue
		}
		var st qqmusic.Stream
		if json.Unmarshal(meta, &st) != nil || !keepable(lv, st.Type) {
			continue
		}
		path := filepath.Join(c.dir, key+"."+st.Type)
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		info, err := f.Stat()
		if err != nil || st.Size <= 0 || info.Size() != st.Size {
			f.Close()
			continue
		}
		// Played now: the last to go.
		touchLRU(path, info.ModTime())
		return opened(f, st.Size), &st, true
	}
	return nil, nil, false
}

// LookupCover returns a cached cover image for url, refreshing its LRU timestamp.
func (c *Cache) LookupCover(url string) ([]byte, bool) {
	if c == nil || url == "" {
		return nil, false
	}
	path := c.coverPath(url)
	data, modTime, err := readFileWithModTime(path)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	touchLRU(path, modTime)
	return data, true
}

// KeepCover stores a cover image for url on disk within the shared cache limit.
func (c *Cache) KeepCover(url string, data []byte) bool {
	if c == nil || url == "" || len(data) == 0 {
		return false
	}
	path, ok := c.writeAsset(c.coverPath(url), data)
	if ok {
		c.schedulePrune(path, int64(len(data)))
	}
	return ok
}

// DropCover removes any cached cover image for url.
func (c *Cache) DropCover(url string) {
	if c == nil || url == "" {
		return
	}
	os.Remove(c.coverPath(url))
}

// LookupLyrics returns cached lyrics for track id, refreshing its LRU timestamp.
func (c *Cache) LookupLyrics(id int64) (CachedLyrics, bool) {
	if c == nil || id <= 0 {
		return CachedLyrics{}, false
	}
	path := c.lyricPath(id)
	b, modTime, err := readFileWithModTime(path)
	if err != nil {
		return CachedLyrics{}, false
	}
	var cached CachedLyrics
	if json.Unmarshal(b, &cached) != nil {
		return CachedLyrics{}, false
	}
	touchLRU(path, modTime)
	return cached, true
}

// KeepLyrics stores lyrics for track id on disk within the shared cache limit.
func (c *Cache) KeepLyrics(id int64, lrc, translation, timed string) bool {
	if c == nil || id <= 0 {
		return false
	}
	b, err := json.Marshal(CachedLyrics{LRC: lrc, Translation: translation, Timed: timed})
	if err != nil {
		return false
	}
	path, ok := c.writeAsset(c.lyricPath(id), b)
	if ok {
		c.schedulePrune(path, int64(len(b)))
	}
	return ok
}

// MarshalPlaylist encodes pl with its fetch timestamp for disk storage.
func MarshalPlaylist(pl *qqmusic.Playlist) ([]byte, error) {
	return json.Marshal(CachedPlaylist{Playlist: *pl, CachedAt: time.Now()})
}

// LookupPlaylist returns a cached playlist detail and its fetch time,
// refreshing its LRU timestamp on disk.
func (c *Cache) LookupPlaylist(id int64) (*qqmusic.Playlist, time.Time, bool) {
	if c == nil || id <= 0 {
		return nil, time.Time{}, false
	}
	path := c.playlistPath(id)
	b, modTime, err := readFileWithModTime(path)
	if err != nil {
		return nil, time.Time{}, false
	}
	var cached CachedPlaylist
	if json.Unmarshal(b, &cached) != nil || cached.Playlist.ID != id {
		return nil, time.Time{}, false
	}
	touchLRU(path, modTime)
	pl := cached.Playlist
	return &pl, cached.CachedAt, true
}

// KeepPlaylist stores a playlist detail snapshot on disk within the shared cache limit.
func (c *Cache) KeepPlaylist(pl *qqmusic.Playlist) bool {
	if c == nil || pl == nil || pl.ID <= 0 {
		return false
	}
	b, err := MarshalPlaylist(pl)
	if err != nil {
		return false
	}
	return c.KeepPlaylistData(pl.ID, b)
}

// KeepPlaylistData stores pre-marshaled playlist bytes on disk within the shared cache limit.
func (c *Cache) KeepPlaylistData(id int64, data []byte) bool {
	if c == nil || id <= 0 || len(data) == 0 {
		return false
	}
	path, ok := c.writeAsset(c.playlistPath(id), data)
	if ok {
		c.schedulePrune(path, int64(len(data)))
	}
	return ok
}

// DropPlaylist removes any cached detail for playlist id.
func (c *Cache) DropPlaylist(id int64) {
	if c == nil || id <= 0 {
		return
	}
	os.Remove(c.playlistPath(id))
}

// LookupUserPlaylists returns cached made and saved playlist lists for uid.
func (c *Cache) LookupUserPlaylists(uid int64) (made, saved []qqmusic.Playlist, ok bool) {
	made, saved, _, ok = c.LookupUserPlaylistsAt(uid)
	return
}

func (c *Cache) LookupUserPlaylistsAt(uid int64) (made, saved []qqmusic.Playlist, at time.Time, ok bool) {
	if c == nil || uid <= 0 {
		return nil, nil, time.Time{}, false
	}
	path := c.userPlaylistsPath(uid)
	b, modTime, err := readFileWithModTime(path)
	if err != nil {
		return nil, nil, time.Time{}, false
	}
	var cached CachedUserPlaylists
	if json.Unmarshal(b, &cached) != nil {
		return nil, nil, time.Time{}, false
	}
	touchLRU(path, modTime)
	return cached.Made, cached.Saved, cached.CachedAt, true
}

// KeepUserPlaylists stores a user's made and saved playlist lists on disk.
func (c *Cache) KeepUserPlaylists(uid int64, made, saved []qqmusic.Playlist) bool {
	if c == nil || uid <= 0 {
		return false
	}
	b, err := json.Marshal(CachedUserPlaylists{Made: made, Saved: saved, CachedAt: time.Now()})
	if err != nil {
		return false
	}
	path, ok := c.writeAsset(c.userPlaylistsPath(uid), b)
	if ok {
		c.schedulePrune(path, int64(len(b)))
	}
	return ok
}

// DropUserPlaylists removes any cached playlist list for uid.
func (c *Cache) DropUserPlaylists(uid int64) {
	if c == nil || uid <= 0 {
		return
	}
	os.Remove(c.userPlaylistsPath(uid))
}

// MarshalPurchasedSongs encodes purchased single tracks with their fetch time.
func MarshalPurchasedSongs(songs []qqmusic.Track, more bool) ([]byte, error) {
	return json.Marshal(CachedPurchasedSongs{Songs: songs, More: more, CachedAt: time.Now()})
}

// LookupPurchasedSongs returns cached purchased single tracks for uid and refreshes
// the entry's disk LRU timestamp.
func (c *Cache) LookupPurchasedSongs(uid int64) (songs []qqmusic.Track, more bool, cachedAt time.Time, ok bool) {
	if c == nil || uid <= 0 {
		return nil, false, time.Time{}, false
	}
	path := c.purchasedSongsPath(uid)
	b, modTime, err := readFileWithModTime(path)
	if err != nil {
		return nil, false, time.Time{}, false
	}
	var cached CachedPurchasedSongs
	if json.Unmarshal(b, &cached) != nil {
		return nil, false, time.Time{}, false
	}
	touchLRU(path, modTime)
	return cached.Songs, cached.More, cached.CachedAt, true
}

// KeepPurchasedSongs stores purchased single tracks for uid on disk.
func (c *Cache) KeepPurchasedSongs(uid int64, songs []qqmusic.Track, more bool) bool {
	if c == nil || uid <= 0 {
		return false
	}
	b, err := MarshalPurchasedSongs(songs, more)
	if err != nil {
		return false
	}
	return c.KeepPurchasedSongsData(uid, b)
}

// KeepPurchasedSongsData stores pre-marshaled purchased songs bytes on disk.
func (c *Cache) KeepPurchasedSongsData(uid int64, data []byte) bool {
	if c == nil || uid <= 0 || len(data) == 0 {
		return false
	}
	path, ok := c.writeAsset(c.purchasedSongsPath(uid), data)
	if ok {
		c.schedulePrune(path, int64(len(data)))
	}
	return ok
}

// MarshalPurchasedAlbums encodes purchased albums with their fetch time.
func MarshalPurchasedAlbums(albums []qqmusic.AlbumProfile, more bool) ([]byte, error) {
	return json.Marshal(CachedPurchasedAlbums{Albums: albums, More: more, CachedAt: time.Now()})
}

// LookupPurchasedAlbums returns cached purchased albums for uid and refreshes
// the entry's disk LRU timestamp.
func (c *Cache) LookupPurchasedAlbums(uid int64) (albums []qqmusic.AlbumProfile, more bool, cachedAt time.Time, ok bool) {
	if c == nil || uid <= 0 {
		return nil, false, time.Time{}, false
	}
	path := c.purchasedAlbumsPath(uid)
	b, modTime, err := readFileWithModTime(path)
	if err != nil {
		return nil, false, time.Time{}, false
	}
	var cached CachedPurchasedAlbums
	if json.Unmarshal(b, &cached) != nil {
		return nil, false, time.Time{}, false
	}
	touchLRU(path, modTime)
	return cached.Albums, cached.More, cached.CachedAt, true
}

// KeepPurchasedAlbums stores purchased albums for uid on disk.
func (c *Cache) KeepPurchasedAlbums(uid int64, albums []qqmusic.AlbumProfile, more bool) bool {
	if c == nil || uid <= 0 {
		return false
	}
	b, err := MarshalPurchasedAlbums(albums, more)
	if err != nil {
		return false
	}
	return c.KeepPurchasedAlbumsData(uid, b)
}

// KeepPurchasedAlbumsData stores pre-marshaled purchased albums bytes on disk.
func (c *Cache) KeepPurchasedAlbumsData(uid int64, data []byte) bool {
	if c == nil || uid <= 0 || len(data) == 0 {
		return false
	}
	path, ok := c.writeAsset(c.purchasedAlbumsPath(uid), data)
	if ok {
		c.schedulePrune(path, int64(len(data)))
	}
	return ok
}

// DropPurchased removes cached purchased songs and albums for uid.
func (c *Cache) DropPurchased(uid int64) {
	if c == nil || uid <= 0 {
		return
	}
	os.Remove(c.purchasedSongsPath(uid))
	os.Remove(c.purchasedAlbumsPath(uid))
}

func (c *Cache) writeAsset(path string, data []byte) (string, bool) {
	limit := c.currentLimit()
	if limit <= 0 || int64(len(data)) > limit/4 {
		return "", false
	}
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0o700) != nil {
		return "", false
	}
	tmp, err := os.CreateTemp(dir, "*.part")
	if err != nil {
		return "", false
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			tmp.Close()
			os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return "", false
	}
	if err := tmp.Close(); err != nil {
		return "", false
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return "", false
	}
	cleanupTmp = false
	return path, true
}

// download fetches the song of the stream st into a file, to keep once it
// has all come in, or a temporary file if the cache would not keep it.
// Memory is only the fallback when no file can be made or written.
func (c *Cache) download(ctx context.Context, id int64, st *qqmusic.Stream) *download {
	part := c.part(st)
	if part == nil {
		part, _ = temporaryDownloadFile()
		return startDownload(ctx, st.URL, st.Size, part, nil, nil)
	}
	return startDownloadWith(ctx, st.URL, st.Size, part, nil, func(path string, n int64) (*os.File, string, bool, error) {
		return c.keepOpen(id, st, path, n)
	}, c.prune)
}

// part makes a file for a song of the stream st to come into, or returns
// nil if the cache would not keep it. Each has a name of its own: the same
// song played again while it still comes in has another.
func (c *Cache) part(st *qqmusic.Stream) *os.File {
	if c == nil {
		return nil
	}
	limit := c.currentLimit()
	// A song of more than a quarter of it would push out too many.
	if limit <= 0 || st.Size > limit/4 {
		return nil
	}
	if os.MkdirAll(c.dir, 0o700) != nil {
		return nil
	}
	f, err := os.CreateTemp(c.dir, "*.part")
	if err != nil {
		return nil
	}
	return f
}

// keep keeps the song of the stream st, n bytes, from the file part, which
// is closed. It returns where the song is: kept, or still at part.
// Pruning waits until the download has reopened it and released its lock.
func (c *Cache) keep(id int64, st *qqmusic.Stream, part string, n int64) (string, bool) {
	c.pruneMu.Lock()
	defer c.pruneMu.Unlock()
	return c.keepLocked(id, st, part, n)
}

// keepOpen renames and reopens the kept file under pruneMu so concurrent prune
// or Clear calls cannot delete it before the active download reopens it.
func (c *Cache) keepOpen(id int64, st *qqmusic.Stream, part string, n int64) (*os.File, string, bool, error) {
	c.pruneMu.Lock()
	defer c.pruneMu.Unlock()
	path, ok := c.keepLocked(id, st, part, n)
	f, err := os.Open(path)
	return f, path, ok, err
}

func (c *Cache) keepLocked(id int64, st *qqmusic.Stream, part string, n int64) (string, bool) {
	limit := c.currentLimit()
	if n <= 0 || n > limit/4 {
		return part, false
	}
	kept := *st
	if kept.Type == "" {
		kept.Type = "mp3"
	}
	kept.Size = n
	if !keepable(kept.Level, kept.Type) {
		return part, false
	}
	key := cacheKey(id, kept.Level)
	meta, err := json.Marshal(kept)
	if err != nil {
		return part, false
	}
	path := filepath.Join(c.dir, key+"."+kept.Type)
	if os.Rename(part, path) != nil {
		return part, false
	}
	writeAtomicFile(filepath.Join(c.dir, key+".json"), meta)
	return path, true
}

func writeAtomicFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "*.part")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			tmp.Close()
			os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Size returns how many bytes the cached songs, covers and lyrics take.
func (c *Cache) Size() int64 {
	var n int64
	for _, f := range c.items() {
		n += f.size
	}
	return n
}

// Clear drops every song, cover and lyric kept.
func (c *Cache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.pendingBytes = 0
	c.pruneAgain = false
	done := c.pruneDone
	c.mu.Unlock()
	if done != nil {
		<-done
	}
	c.pruneMu.Lock()
	defer c.pruneMu.Unlock()
	for _, f := range c.items() {
		c.remove(f)
	}
}

// Wait blocks until any active background prune finishes.
func (c *Cache) Wait() {
	if c == nil {
		return
	}
	c.mu.Lock()
	done := c.pruneDone
	c.mu.Unlock()
	if done != nil {
		<-done
	}
}

type cachedItem struct {
	path   string
	size   int64
	used   time.Time
	isSong bool
}

func (c *Cache) songs() []cachedItem {
	return c.scanSongs(false)
}

func (c *Cache) scanSongs(dropOldParts bool) []cachedItem {
	var out []cachedItem
	entries, _ := os.ReadDir(c.dir)
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if dropOldParts && ext == ".part" {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
				os.Remove(filepath.Join(c.dir, e.Name()))
			}
			continue
		}
		if ext != ".mp3" && ext != ".flac" {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, cachedItem{filepath.Join(c.dir, e.Name()), info.Size(), info.ModTime(), true})
	}
	return out
}

func (c *Cache) items() []cachedItem {
	return c.scanItems(false)
}

func (c *Cache) scanItems(dropOldParts bool) []cachedItem {
	out := c.scanSongs(dropOldParts)
	out = appendDirItems(out, filepath.Join(c.dir, coversSubdir), coverExt, dropOldParts)
	out = appendDirItems(out, filepath.Join(c.dir, lyricsSubdir), lyricExt, dropOldParts)
	out = appendDirItems(out, filepath.Join(c.dir, playlistsSubdir), playlistExt, dropOldParts)
	out = appendDirItems(out, filepath.Join(c.dir, purchasedSubdir), purchasedExt, dropOldParts)
	out = appendDirItems(out, filepath.Join(c.dir, homeSubdir), homeExt, dropOldParts)
	return out
}

func appendDirItems(out []cachedItem, dir, wantExt string, dropOldParts bool) []cachedItem {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if dropOldParts && ext == ".part" {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
				os.Remove(filepath.Join(dir, e.Name()))
			}
			continue
		}
		if ext != wantExt {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, cachedItem{filepath.Join(dir, e.Name()), info.Size(), info.ModTime(), false})
	}
	return out
}

func (c *Cache) remove(item cachedItem) bool {
	if err := os.Remove(item.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false
	}
	if item.isSong {
		os.Remove(strings.TrimSuffix(item.path, filepath.Ext(item.path)) + ".json")
	}
	return true
}

func touchLRU(path string, modTime time.Time) {
	if modTime.IsZero() || time.Since(modTime) < lruTouchInterval {
		return
	}
	now := time.Now()
	os.Chtimes(path, now, now)
}

func readFileWithModTime(path string) ([]byte, time.Time, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer f.Close()
	var modTime time.Time
	var size int64
	if info, statErr := f.Stat(); statErr == nil {
		modTime = info.ModTime()
		size = info.Size()
	}
	if size >= 0 && size < 1<<30 {
		buf := make([]byte, size+1)
		n, readErr := io.ReadFull(f, buf)
		if readErr == io.EOF || readErr == io.ErrUnexpectedEOF {
			return buf[:n], modTime, nil
		}
		if readErr != nil {
			return nil, time.Time{}, readErr
		}
		rest, restErr := io.ReadAll(f)
		if restErr != nil {
			return nil, time.Time{}, restErr
		}
		return append(buf[:n], rest...), modTime, nil
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, time.Time{}, err
	}
	return data, modTime, nil
}

// schedulePrune coalesces small-asset writes into one background prune once
// enough bytes have been written or enough time has passed.
func (c *Cache) schedulePrune(keep string, added int64) {
	if c == nil {
		return
	}
	now := time.Now()
	c.mu.Lock()
	c.pendingBytes += added
	if keep != "" {
		c.pruneKeep = keep
	}
	var batch int64
	if c.limit > 0 {
		batch = min(max(c.limit/8, min(minPruneBatch, max(c.limit/4, 1))), maxPruneBatch)
	}
	due := c.pendingBytes >= batch || c.lastPrune.IsZero() || now.Sub(c.lastPrune) >= pruneInterval
	if !due {
		c.mu.Unlock()
		return
	}
	if c.pruneActive {
		c.pruneAgain = true
		c.mu.Unlock()
		return
	}
	c.pruneActive = true
	c.pendingBytes = 0
	c.lastPrune = now
	target := c.pruneKeep
	done := make(chan struct{})
	c.pruneDone = done
	c.mu.Unlock()
	go func() {
		for {
			c.prune(target)
			c.mu.Lock()
			if !c.pruneAgain {
				c.pruneActive = false
				c.pruneDone = nil
				close(done)
				c.mu.Unlock()
				return
			}
			c.pruneAgain = false
			c.pendingBytes = 0
			c.lastPrune = time.Now()
			target = c.pruneKeep
			c.mu.Unlock()
		}
	}()
}

// prune drops the entries used longest ago until the rest fit the limit,
// but keep, the entry just kept.
func (c *Cache) prune(keep string) {
	if c == nil {
		return
	}
	c.pruneMu.Lock()
	defer c.pruneMu.Unlock()
	c.mu.Lock()
	limit := c.limit
	now := time.Now()
	dropParts := c.lastDropPart.IsZero() || now.Sub(c.lastDropPart) >= partSweepInterval
	if dropParts {
		c.lastDropPart = now
	}
	c.mu.Unlock()
	items := c.scanItems(dropParts)
	var total int64
	for _, f := range items {
		total += f.size
	}
	if total <= limit {
		return
	}
	slices.SortFunc(items, func(a, b cachedItem) int { return a.used.Compare(b.used) })
	for _, f := range items {
		if total <= limit {
			return
		}
		if f.path != keep && c.remove(f) {
			total -= f.size
		}
	}
}
