package main

import (
	"fmt"
	"os"
	"path/filepath"

	"q2-podcasts/internal/library"
	"q2-podcasts/internal/q2"
)

// Covers on the Q2's rows (q2-pod's docs/internals.md, Card apps, Covers; caps word art): a row
// whose JPEG is at <art-dir>/<key>.jpg when the reply is sent is drawn with it, key being FNV-1a 32
// of the row's uri, a tab and its context, in 8 lowercase hex digits. Shows' rows get each show's
// small cover, which the library keeps on the card (library.Art) and is copied here once a run, and
// again when the feed's cover changes.

// artKey is a row's cover file's name, without .jpg.
func artKey(uri, context string) string {
	h := uint32(2166136261)
	for _, s := range []string{uri, "\t", context} {
		for i := 0; i < len(s); i++ {
			h = (h ^ uint32(s[i])) * 16777619
		}
	}
	return fmt.Sprintf("%08x", h)
}

// rowArt puts show s's cover where Q2 Pod looks for its row's (list "show" <key>).
func (a *app) rowArt(s library.ShowInfo) {
	if s.Art == "" {
		return
	}
	a.mu.Lock()
	done := a.artSent[s.Key] == s.ArtOf
	a.mu.Unlock()
	if done {
		return
	}
	b, err := os.ReadFile(s.Art)
	if err != nil { // the card away (USB storage): tried again at the next reply
		return
	}
	os.MkdirAll(a.opts.art, 0o755)
	if q2.WriteFile(filepath.Join(a.opts.art, artKey("show", s.Key)+".jpg"), b) != nil {
		return
	}
	a.mu.Lock()
	a.artSent[s.Key] = s.ArtOf
	a.mu.Unlock()
}
