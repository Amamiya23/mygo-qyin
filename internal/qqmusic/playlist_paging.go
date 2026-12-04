package qqmusic

import (
	"context"
	"sync"
)

const playlistPageSize = 100

type playlistPageResult struct {
	data     object
	tracks   []Track
	rawCount int
	err      error
}

// prefetchPlaylistPages fetches fixed-offset pages after page zero. It returns
// results in offset order through the first error, short page, or final page.
func prefetchPlaylistPages(pages int, fetch func(context.Context, int) (object, []Track, int, error), hasMore func(object) bool) []playlistPageResult {
	results := make([]playlistPageResult, pages)
	workers := min(pages, 4)
	inFlight := make(map[int]context.CancelFunc, workers)
	nextPage, stopPage := 0, pages
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				mu.Lock()
				if nextPage >= stopPage {
					mu.Unlock()
					return
				}
				idx := nextPage
				nextPage++
				ctx, cancel := context.WithCancel(context.Background())
				inFlight[idx] = cancel
				mu.Unlock()

				data, tracks, rawCount, err := fetch(ctx, (idx+1)*playlistPageSize)
				cancel()
				results[idx] = playlistPageResult{data: data, tracks: tracks, rawCount: rawCount, err: err}
				stop := err != nil || rawCount < playlistPageSize || !hasMore(data)

				mu.Lock()
				delete(inFlight, idx)
				if stop && idx+1 < stopPage {
					stopPage = idx + 1
					for later, cancel := range inFlight {
						if later > idx {
							cancel()
						}
					}
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return results[:stopPage]
}
