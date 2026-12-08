package player

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CacheMove retains enough information to undo a move until settings commit.
type CacheMove struct {
	source string
	files  []cacheMovedFile
}

type cacheMovedFile struct {
	source, target, backup string
}

type cacheMoveTransaction = CacheMove

var moveCacheRename = os.Rename

// MoveToContext moves complete cache entries. The caller must either Commit
// after persisting settings, or Rollback if persisting them fails.
func (c *Cache) MoveToContext(ctx context.Context, target *Cache, progress func(done, total int64)) (*CacheMove, error) {
	move := &CacheMove{}
	if c != nil {
		move.source = c.dir
	}
	if c != nil && target != nil {
		a, _ := filepath.Abs(c.dir)
		b, _ := filepath.Abs(target.dir)
		ai, ae := os.Stat(a)
		bi, be := os.Stat(b)
		if a == b || ae == nil && be == nil && os.SameFile(ai, bi) {
			move.source = ""
		}
	}
	_, err := c.transferToContext(ctx, target, progress, move)
	if err != nil {
		return nil, errors.Join(err, move.Rollback())
	}
	return move, nil
}

func (m *CacheMove) moveFile(ctx context.Context, file cacheMigrationFile, dir string, progress func(int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dest := filepath.Join(dir, filepath.Base(file.path))
	entry := cacheMovedFile{source: file.path, target: dest}
	if info, err := os.Lstat(dest); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("destination is not a regular file: %s", dest)
		}
		// Keep a pre-existing destination so rollback restores it too.
		tmp, err := os.CreateTemp(dir, ".lilt-migrate-backup-*")
		if err != nil {
			return err
		}
		entry.backup = tmp.Name()
		if err = tmp.Close(); err != nil {
			os.Remove(entry.backup)
			return err
		}
		if err = os.Remove(entry.backup); err != nil {
			return err
		}
		if err = os.Rename(dest, entry.backup); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := moveCacheFile(ctx, file, dir, progress); err != nil {
		if entry.backup != "" {
			err = errors.Join(err, os.Rename(entry.backup, dest))
		}
		return err
	}
	m.files = append(m.files, entry)
	return nil
}

// Rename is the common path; copying into a temporary target and removing the
// source immediately also works across volumes.
func moveCacheFile(ctx context.Context, file cacheMigrationFile, dir string, progress func(int64)) error {
	dest := filepath.Join(dir, filepath.Base(file.path))
	if err := moveCacheRename(file.path, dest); err == nil {
		progress(file.size)
		return nil
	} else if errors.Is(err, os.ErrNotExist) {
		return errMigrationSourceMissing
	}
	if err := file.copyToContext(ctx, dir, progress); err != nil {
		return err
	}
	if err := os.Remove(file.path); err != nil {
		return errors.Join(err, os.Remove(dest))
	}
	return nil
}

// Rollback restores the source and any pre-existing destination entries.
func (m *CacheMove) Rollback() error {
	var failures []error
	for i := len(m.files) - 1; i >= 0; i-- {
		f := m.files[i]
		info, err := os.Stat(f.target)
		if err == nil {
			err = moveCacheFile(context.Background(), cacheMigrationFile{f.target, info.Size(), info.ModTime()}, filepath.Dir(f.source), func(int64) {})
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("restore %s: %w", f.source, err))
			continue
		}
		if f.backup != "" {
			if err := os.Rename(f.backup, f.target); err != nil {
				failures = append(failures, err)
			}
		}
	}
	m.files = nil
	return errors.Join(failures...)
}

// Commit removes backups and abandoned partial files, then prunes only empty
// cache-owned directories and the optional empty Lilt wrapper.
func (m *CacheMove) Commit() error {
	var failures []error
	for _, f := range m.files {
		if f.backup != "" {
			if err := os.Remove(f.backup); err != nil {
				failures = append(failures, err)
			}
		}
	}
	if m.source != "" {
		for _, sub := range []string{coversSubdir, lyricsSubdir, playlistsSubdir, purchasedSubdir, homeSubdir, ""} {
			dir := filepath.Join(m.source, sub)
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".part") {
					if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
						failures = append(failures, err)
					}
				}
			}
			os.Remove(dir) // Preserve directories containing unrelated files.
		}
		parent := filepath.Dir(m.source)
		if filepath.Base(parent) == "Lilt" {
			os.Remove(parent)
		}
	}
	m.files = nil
	return errors.Join(failures...)
}
