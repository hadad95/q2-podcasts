package library

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"q2-podcasts/internal/q2"
	"q2-podcasts/internal/tag"
)

// ArtPx is a side of a show's small cover, the Q2's list rows' (Q2 Pod draws a row's cover in 64 px).
const ArtPx = 64

// artPath is a show's small cover on the card: kept, so it is fetched once, not each run.
func (l *Library) artPath(key string) string { return filepath.Join(l.o.Dir, "art", key+".jpg") }

// Art makes the small covers shows lack, or whose feed's cover has changed, one at a time until ctx
// ends; how many it made. A cover that can't be had is tried again next run.
func (l *Library) Art(ctx context.Context) int {
	l.arting.Store(true)
	defer l.arting.Store(false)
	type want struct{ key, image string }
	var todo []want
	l.mu.Lock()
	for _, s := range l.shows {
		if s.c != nil && s.c.Image != "" && s.c.ArtOf != s.c.Image {
			todo = append(todo, want{s.Key, s.c.Image})
		}
	}
	l.mu.Unlock()
	n := 0
	for _, w := range todo {
		if ctx.Err() != nil {
			break
		}
		small := tag.Thumb(l.cover(ctx, w.image), ArtPx)
		if small == nil {
			continue
		}
		os.MkdirAll(filepath.Dir(l.artPath(w.key)), 0o755)
		if q2.WriteFile(l.artPath(w.key), small) != nil {
			continue
		}
		l.mu.Lock()
		s := l.find(w.key)
		if s == nil || s.c == nil || s.c.Image != w.image { // gone, or its cover changed meanwhile
			l.mu.Unlock()
			continue
		}
		s.c.ArtOf = w.image
		b, _ := json.Marshal(s.c)
		l.mu.Unlock()
		l.saveCache(w.key, b)
		n++
	}
	return n
}

// Arting is whether Art runs: standby would break its fetches.
func (l *Library) Arting() bool { return l.arting.Load() }
