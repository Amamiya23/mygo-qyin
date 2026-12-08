package player

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lilt/internal/qqmusic"
)

var errMigrationSourceMissing = errors.New("migration source disappeared")

// CopyTo copies complete songs, covers and lyrics into target before playback
// starts. The caller commits the new cache setting before calling cleanup to
// remove the old files. A same-name target is replaced only after its source
// has been fully copied.
func (c *Cache) CopyTo(target *Cache, progress func(done, total int64)) (cleanup func() error, err error) {
	return c.CopyToContext(context.Background(), target, progress)
}

// CopyToContext copies cache entries until complete or cancelled. Cleanup is
// returned only after a successful copy and removes only complete entries.
func (c *Cache) CopyToContext(ctx context.Context, target *Cache, progress func(done, total int64)) (cleanup func() error, err error) {
	return c.transferToContext(ctx, target, progress, nil)
}

func (c *Cache) transferToContext(ctx context.Context, target *Cache, progress func(done, total int64), move *cacheMoveTransaction) (cleanup func() error, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || target == nil {
		return nil, errors.New("cache migration requires a source and target")
	}
	c.Wait()
	target.Wait()
	sourceDir, err := filepath.Abs(c.dir)
	if err != nil {
		return nil, err
	}
	targetDir, err := filepath.Abs(target.dir)
	if err != nil {
		return nil, err
	}
	noop := func() error { return nil }
	if sourceDir == targetDir {
		return noop, nil
	}
	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		return nil, err
	}
	sourceInfo, err := os.Stat(sourceDir)
	if errors.Is(err, os.ErrNotExist) {
		return noop, nil
	}
	if err != nil {
		return nil, err
	}
	targetInfo, err := os.Stat(targetDir)
	if err != nil {
		return nil, err
	}
	if os.SameFile(sourceInfo, targetInfo) {
		return noop, nil
	}
	entries, err := os.ReadDir(sourceDir)
	if err != nil {
		return nil, err
	}
	var songs []cacheMigrationSong
	var total int64
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ext := filepath.Ext(entry.Name())
		if ext != ".mp3" && ext != ".flac" {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		audioPath := filepath.Join(sourceDir, entry.Name())
		metaPath := strings.TrimSuffix(audioPath, ext) + ".json"
		meta, err := os.ReadFile(metaPath)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var stream qqmusic.Stream
		if json.Unmarshal(meta, &stream) != nil || stream.Size != info.Size() ||
			stream.Type != strings.TrimPrefix(ext, ".") || !keepable(stream.Level, stream.Type) {
			continue
		}
		metaInfo, err := os.Stat(metaPath)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		song := cacheMigrationSong{
			audio: cacheMigrationFile{audioPath, info.Size(), info.ModTime()},
			meta:  cacheMigrationFile{metaPath, metaInfo.Size(), metaInfo.ModTime()},
		}
		songs = append(songs, song)
		total += song.audio.size + song.meta.size
	}
	covers, coverBytes, err := collectMigrationAssets(filepath.Join(sourceDir, coversSubdir), coversSubdir, coverExt, false)
	if err != nil {
		return nil, err
	}
	lyricsAssets, lyricBytes, err := collectMigrationAssets(filepath.Join(sourceDir, lyricsSubdir), lyricsSubdir, lyricExt, true)
	if err != nil {
		return nil, err
	}
	playlistAssets, playlistBytes, err := collectMigrationAssets(filepath.Join(sourceDir, playlistsSubdir), playlistsSubdir, playlistExt, false)
	if err != nil {
		return nil, err
	}
	purchasedAssets, purchasedBytes, err := collectMigrationAssets(filepath.Join(sourceDir, purchasedSubdir), purchasedSubdir, purchasedExt, false)
	if err != nil {
		return nil, err
	}
	homeAssets, homeBytes, err := collectMigrationAssets(filepath.Join(sourceDir, homeSubdir), homeSubdir, homeExt, false)
	if err != nil {
		return nil, err
	}
	assets := append(covers, lyricsAssets...)
	assets = append(assets, playlistAssets...)
	assets = append(assets, purchasedAssets...)
	assets = append(assets, homeAssets...)
	total += coverBytes + lyricBytes + playlistBytes + purchasedBytes + homeBytes
	var done int64
	advance := func(n int64) {
		done += n
		if progress != nil {
			progress(done, total)
		}
	}
	advance(0)
	transfer := func(file cacheMigrationFile, dir string) error {
		if move != nil {
			err := move.moveFile(ctx, file, dir, advance)
			if errors.Is(err, errMigrationSourceMissing) {
				return fmt.Errorf("source disappeared: %s", file.path)
			}
			return err
		}
		return file.copyToContext(ctx, dir, advance)
	}
	var copiedSongs []cacheMigrationSong
	for _, song := range songs {
		complete := true
		for _, file := range []cacheMigrationFile{song.audio, song.meta} {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if err := transfer(file, targetDir); errors.Is(err, errMigrationSourceMissing) {
				advance(file.size)
				complete = false
			} else if err != nil {
				return nil, fmt.Errorf("copy cache %s: %w", filepath.Base(file.path), err)
			}
		}
		if complete {
			copiedSongs = append(copiedSongs, song)
		}
	}
	var copiedAssets []cacheMigrationAsset
	for _, asset := range assets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		destDir := filepath.Join(targetDir, asset.subDir)
		if err := os.MkdirAll(destDir, 0o700); err != nil {
			return nil, fmt.Errorf("create cache dir %s: %w", asset.subDir, err)
		}
		if err := transfer(asset.file, destDir); errors.Is(err, errMigrationSourceMissing) {
			advance(asset.file.size)
			continue
		} else if err != nil {
			return nil, fmt.Errorf("copy cache %s: %w", filepath.Base(asset.file.path), err)
		}
		copiedAssets = append(copiedAssets, asset)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return func() error {
		c.Wait()
		var failures []error
		for _, song := range copiedSongs {
			if err := os.Remove(song.audio.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				failures = append(failures, err)
				continue // Keep the matching metadata while the source audio remains.
			}
			if err := os.Remove(song.meta.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				failures = append(failures, err)
			}
		}
		for _, asset := range copiedAssets {
			if err := os.Remove(asset.file.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				failures = append(failures, err)
			}
		}
		return errors.Join(failures...)
	}, nil
}

type cacheMigrationSong struct {
	audio, meta cacheMigrationFile
}

type cacheMigrationAsset struct {
	subDir string
	file   cacheMigrationFile
}

type cacheMigrationFile struct {
	path     string
	size     int64
	modified time.Time
}

func collectMigrationAssets(dir, subDir, wantExt string, validateLyrics bool) ([]cacheMigrationAsset, int64, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	var out []cacheMigrationAsset
	var total int64
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != wantExt {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if validateLyrics {
			b, err := os.ReadFile(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, 0, err
			}
			var cached CachedLyrics
			if json.Unmarshal(b, &cached) != nil {
				continue
			}
		}
		out = append(out, cacheMigrationAsset{
			subDir: subDir,
			file:   cacheMigrationFile{path, info.Size(), info.ModTime()},
		})
		total += info.Size()
	}
	return out, total, nil
}

func (f cacheMigrationFile) copyTo(dir string, progress func(int64)) error {
	return f.copyToContext(context.Background(), dir, progress)
}

func (f cacheMigrationFile) copyToContext(ctx context.Context, dir string, progress func(int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	source, err := os.Open(f.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errMigrationSourceMissing
		}
		return err
	}
	defer source.Close()
	temp, err := os.CreateTemp(dir, ".lilt-migrate-*")
	if err != nil {
		return err
	}
	defer func() {
		temp.Close()
		os.Remove(temp.Name())
	}()
	n, err := io.Copy(cacheMigrationWriter{temp, progress, ctx}, source)
	if err != nil {
		return err
	}
	if n != f.size {
		return fmt.Errorf("copied %d bytes, expected %d", n, f.size)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chtimes(temp.Name(), f.modified, f.modified); err != nil {
		return err
	}
	return os.Rename(temp.Name(), filepath.Join(dir, filepath.Base(f.path)))
}

type cacheMigrationWriter struct {
	io.Writer
	progress func(int64)
	ctx      context.Context
}

func (w cacheMigrationWriter) Write(b []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := w.Writer.Write(b)
	w.progress(int64(n))
	return n, err
}
