package library

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"q2-podcasts/internal/feed"
	"q2-podcasts/internal/q2"
)

// From the Beginning: a show's episodes oldest first, past the newest MaxEpisodes its cache keeps.
// A show whose feed fits in the cache lists the cache. A longer one's feed is read whole once, on
// request, into feeds/<key>.all on the card: a header line, then an episode a line, oldest first.
// A page reads the file's ids and dates, then only its own episodes; episodes the feed added
// since come from the cache after the file's. Nothing in it downloads by itself: an episode is
// added to the cache's Kept (Pin) only when someone asks for it.

// ErrNotRead is From the Beginning for a show whose whole feed hasn't been read yet (ReadAll).
var ErrNotRead = errors.New("the whole feed hasn't been read yet")

// allHead is feeds/<key>.all's first line.
type allHead struct {
	Made    time.Time `json:"made"`
	Count   int       `json:"count"`
	Partial bool      `json:"partial,omitempty"`
}

// Archive is a page of From the Beginning.
type Archive struct {
	Episodes []EpisodeInfo
	Total    int       // episodes in the list
	Next     int       // the next page's offset; 0 at the end
	Read     time.Time // when the whole feed was read; zero for a show the cache holds whole
	Partial  bool      // the feed was cut short as it was read: its oldest episodes are missing
	First    int       // the oldest episode's number, when the feed numbers them; 0 unknown
}

func (l *Library) allPath(key string) string { return filepath.Join(l.o.Dir, "feeds", key+".all") }

// whole is whether s's cache holds its whole feed, so From the Beginning needs no file: the feed
// listed no more than the cache keeps (a cache from before Total was kept: fewer than it keeps).
func whole(c *cache) bool {
	if c == nil {
		return true
	}
	return !c.Partial && (c.Total > 0 && c.Total <= MaxEpisodes || c.Total == 0 && len(c.Episodes) < MaxEpisodes)
}

// ReadAll reads a show's whole feed into its From the Beginning file. Unconditional: an ETag would
// say "not modified" to a feed the cache already holds the newest of.
func (l *Library) ReadAll(ctx context.Context, key string) error {
	l.reading.Add(1)
	defer l.reading.Add(-1)
	l.mu.Lock()
	s := l.find(key)
	if s == nil {
		l.mu.Unlock()
		return ErrNoShow
	}
	u := s.URL
	l.mu.Unlock()
	r, err := l.fetch(ctx, u, "", "", false)
	if err != nil {
		return err
	}
	eps := r.Feed.Episodes // newest first: written backwards, oldest first
	tmp := l.allPath(key) + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	enc.Encode(allHead{Made: time.Now(), Count: len(eps), Partial: r.Partial})
	for i := len(eps) - 1; i >= 0; i-- {
		enc.Encode(eps[i])
	}
	err = w.Flush()
	if err == nil && q2.OnCard(tmp) {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, l.allPath(key))
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	l.mu.Lock()
	if l.find(key) != s { // unsubscribed meanwhile
		os.Remove(l.allPath(key))
	}
	l.mu.Unlock()
	log.Printf("read %s whole: %d episodes", s.Title, len(eps))
	return nil
}

// ReadingAll is whether a whole feed is being read: standby would break it.
func (l *Library) ReadingAll() bool { return l.reading.Load() > 0 }

// ForgetAll drops a show's From the Beginning file, so the next look reads the feed again.
func (l *Library) ForgetAll(key string) { os.Remove(l.allPath(key)) }

// scanAll reads the file's header and calls fn with each episode line's number (from 0) and bytes,
// oldest first, until fn says stop.
func (l *Library) scanAll(key string, fn func(i int, line []byte) bool) (allHead, error) {
	var h allHead
	f, err := os.Open(l.allPath(key))
	if os.IsNotExist(err) {
		return h, ErrNotRead
	}
	if err != nil {
		return h, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20) // an episode's fields are cut to feed.MaxText each
	if !sc.Scan() || json.Unmarshal(sc.Bytes(), &h) != nil {
		return h, ErrNotRead // a damaged file is read again
	}
	for i := 0; sc.Scan(); i++ {
		if !fn(i, sc.Bytes()) {
			break
		}
	}
	return h, sc.Err()
}

// ref is an episode of From the Beginning before it is read: a line of the file (line >= 0), or
// one of the cache's (ep).
type ref struct {
	guid string
	date time.Time
	line int
	ep   feed.Episode
}

// Archive is From the Beginning's page from off, at most n episodes: ErrNotRead when the show's
// feed must be read whole first.
func (l *Library) Archive(key string, off, n int) (Archive, error) {
	l.mu.Lock()
	s := l.find(key)
	if s == nil {
		l.mu.Unlock()
		return Archive{}, ErrNoShow
	}
	var cached []feed.Episode
	if s.c != nil {
		cached = append(s.c.Episodes[:len(s.c.Episodes):len(s.c.Episodes)], s.c.Kept...)
	}
	isWhole := whole(s.c)
	l.mu.Unlock()

	var out Archive
	var refs []ref
	inFile := map[string]bool{}
	if !isWhole {
		h, err := l.scanAll(key, func(i int, line []byte) bool {
			var e struct {
				GUID string    `json:"guid"`
				Date time.Time `json:"date"`
			}
			if json.Unmarshal(line, &e) == nil {
				refs = append(refs, ref{guid: e.GUID, date: e.Date, line: i})
				inFile[e.GUID] = true
			}
			return true
		})
		if err != nil {
			return Archive{}, err
		}
		out.Read, out.Partial = h.Made, h.Partial
	}
	var extra []ref // the cache's that the file hasn't: all of them for a show it holds whole
	for _, e := range cached {
		if !inFile[e.GUID] {
			extra = append(extra, ref{guid: e.GUID, date: e.Date, line: -1, ep: e})
		}
	}
	sort.SliceStable(extra, func(i, j int) bool { return extra[i].date.Before(extra[j].date) })
	refs = append(refs, extra...) // the file's are oldest first already, and older than the feed's new ones

	out.Total = len(refs)
	end := min(off+n, len(refs))
	if end < len(refs) {
		out.Next = end
	}
	page := refs[min(off, end):end]
	want := map[int]int{} // a file line: its place in page
	for i, r := range page {
		if r.line >= 0 {
			want[r.line] = i
		}
	}
	if len(want) > 0 {
		left := len(want)
		l.scanAll(key, func(i int, line []byte) bool {
			if p, ok := want[i]; ok {
				json.Unmarshal(line, &page[p].ep)
				left--
			}
			return left > 0
		})
	}
	if len(refs) > 0 {
		first := refs[0]
		if first.line >= 0 && first.ep.GUID == "" { // not on this page: its number read alone
			l.scanAll(key, func(i int, line []byte) bool {
				json.Unmarshal(line, &first.ep)
				return false
			})
		}
		out.First = first.ep.Number
	}

	l.mu.Lock()
	if s = l.find(key); s == nil || s.c == nil {
		l.mu.Unlock()
		return out, nil
	}
	eps := make([]EpisodeInfo, 0, len(page))
	var taken map[string]bool
	for _, r := range page {
		eid := EpisodeID(r.guid)
		if i, ok := s.index[eid]; ok { // the cache's: its name, and its address as fetched last
			eps = append(eps, l.episode(s, s.at(i)))
			continue
		}
		if taken == nil {
			taken = make(map[string]bool, len(s.names))
			for _, n := range s.names {
				taken[strings.ToLower(n)] = true
			}
		}
		e := l.episode(s, r.ep) // the name Pin will give it: a file an older version left is found
		e.Path = filepath.Join(l.o.Root, s.Folder, nameFor(r.ep, taken))
		eps = append(eps, e)
	}
	l.mu.Unlock()
	out.Episodes = l.mark(eps)
	return out, nil
}

// Pin adds an episode of From the Beginning to the show's Kept, so it can be downloaded and is
// found as the cache's are, by the same id and file name. One the cache has already is left.
func (l *Library) Pin(key, eid string) error {
	l.mu.Lock()
	s := l.find(key)
	if s == nil {
		l.mu.Unlock()
		return ErrNoShow
	}
	_, known := s.index[eid]
	l.mu.Unlock()
	if known {
		return nil
	}
	var found *feed.Episode
	l.scanAll(key, func(i int, line []byte) bool {
		var e feed.Episode
		if json.Unmarshal(line, &e) == nil && EpisodeID(e.GUID) == eid {
			found = &e
			return false
		}
		return true
	})
	if found == nil {
		return ErrNoEpisode
	}
	l.mu.Lock()
	if s = l.find(key); s == nil || s.c == nil {
		l.mu.Unlock()
		return ErrNoShow
	}
	if _, known := s.index[eid]; !known {
		c := *s.c
		c.Kept = append(c.Kept[:len(c.Kept):len(c.Kept)], *found)
		sort.SliceStable(c.Kept, func(i, j int) bool { return c.Kept[i].Date.After(c.Kept[j].Date) })
		s.setCache(&c)
	}
	b, _ := json.Marshal(s.c)
	l.mu.Unlock()
	l.saveCache(key, b)
	return nil
}
