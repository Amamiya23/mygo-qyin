package player

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/audio"
)

// Moving a cache releases its files immediately and leaves unrelated files alone.
func TestCacheMoveAndCleanup(t *testing.T) {
	for _, fallback := range []bool{false, true} {
		t.Run(map[bool]string{false: "rename", true: "copy"}[fallback], func(t *testing.T) {
			root := t.TempDir()
			src := filepath.Join(root, "old", "Lilt", "songs")
			dst := filepath.Join(root, "new", "songs")
			files := migrationSong(t, src, "1-exhigh.mp3", "recording")
			personal := filepath.Join(root, "old", "personal.mp3")
			if err := os.WriteFile(personal, []byte("personal"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(src, "covers"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(src, "covers", "old.part"), []byte("part"), 0600); err != nil {
				t.Fatal(err)
			}
			previous := moveCacheRename
			if fallback {
				moveCacheRename = func(_, _ string) error { return errors.New("cross-device") }
			}
			defer func() { moveCacheRename = previous }()
			move, err := NewCache(src, 1<<20).MoveToContext(context.Background(), NewCache(dst, 1<<20), nil)
			if err != nil {
				t.Fatal(err)
			}
			for name, content := range files {
				if _, err := os.Stat(filepath.Join(src, name)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("source remains: %s: %v", name, err)
				}
				got, err := os.ReadFile(filepath.Join(dst, name))
				if err != nil || string(got) != string(content) {
					t.Fatalf("target %s: %q, %v", name, got, err)
				}
			}
			if err := move.Commit(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, "old", "Lilt")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("wrapper remains: %v", err)
			}
			if got, err := os.ReadFile(personal); err != nil || string(got) != "personal" {
				t.Fatalf("personal file: %q, %v", got, err)
			}
		})
	}
}

// A failed move restores already moved files and the previous destination contents.
func TestCacheMoveRollback(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "source"), filepath.Join(root, "target")
	files := migrationSong(t, src, "1-exhigh.mp3", "recording")
	migrationSong(t, dst, "1-exhigh.mp3", "older")
	if err := os.Mkdir(filepath.Join(dst, "1-exhigh.json"), 0700); err == nil {
		t.Fatal("expected existing metadata")
	}
	if err := os.Remove(filepath.Join(dst, "1-exhigh.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dst, "1-exhigh.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := NewCache(src, 1<<20).MoveToContext(context.Background(), NewCache(dst, 1<<20), nil); err == nil {
		t.Fatal("move succeeded")
	}
	for name, content := range files {
		got, err := os.ReadFile(filepath.Join(src, name))
		if err != nil || string(got) != string(content) {
			t.Fatalf("source %s: %q, %v", name, got, err)
		}
	}
	got, err := os.ReadFile(filepath.Join(dst, "1-exhigh.mp3"))
	if err != nil || string(got) != "older" {
		t.Fatalf("previous target: %q, %v", got, err)
	}
}

type stubAudioStream struct {
	audio.Decoder
	dl     *download
	closed bool
}

func (s *stubAudioStream) Close() error                   { s.closed = true; s.dl.Close(); return nil }
func (s *stubAudioStream) source() (*download, *spectrum) { return s.dl, nil }

// Suspending playback for a cache move closes open file handles so Windows can move the song immediately.
func TestPlayerSuspendForCacheMoveReleasesFile(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "old", "Lilt", "songs")
	dst := filepath.Join(root, "new", "Lilt", "songs")
	migrationSong(t, src, "1-exhigh.mp3", "open song")

	srcCache := NewCache(src, 1<<20)
	dl, _, ok := srcCache.lookup(1, "exhigh")
	if !ok {
		t.Fatal("cached song not found")
	}
	p := New(func(func()) {})
	p.Cache = srcCache
	st := &stubAudioStream{dl: dl}
	p.stream = st

	wait, _ := p.SuspendForCacheMove()
	wait(context.Background())
	if !st.closed {
		t.Fatal("active stream was not closed before cache move")
	}
	move, err := srcCache.MoveToContext(context.Background(), NewCache(dst, 1<<20), nil)
	if err != nil {
		t.Fatalf("move failed after releasing handle: %v", err)
	}
	if err := move.Commit(); err != nil {
		t.Fatalf("commit failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(src, "1-exhigh.mp3")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old song still exists after move: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "1-exhigh.mp3")); err != nil || string(got) != "open song" {
		t.Fatalf("moved song = %q, %v", got, err)
	}
}
