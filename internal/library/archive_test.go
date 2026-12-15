package library

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// longShow is a feed of n numbered episodes, an hour apart, newest first; cut, the response stops
// halfway, as a dropped connection or MaxFeed leaves it.
type longShow struct {
	*httptest.Server
	mu  sync.Mutex
	n   int
	cut bool
}

func newLongShow(t *testing.T, n int) *longShow {
	ls := &longShow{n: n}
	base := time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		ls.mu.Lock()
		n, cut := ls.n, ls.cut
		ls.mu.Unlock()
		var b strings.Builder
		b.WriteString(`<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>Long Run</title>`)
		for i := n; i >= 1; i-- {
			fmt.Fprintf(&b, `<item><title>Episode %d</title><guid>e%d</guid><pubDate>%s</pubDate><itunes:episode>%d</itunes:episode>
<enclosure url="%s/a/%d.mp3" type="audio/mpeg"/></item>`, i, i, base.Add(time.Duration(i)*time.Hour).Format(time.RFC1123Z), i, ls.URL, i)
		}
		b.WriteString(`</channel></rss>`)
		body := b.String()
		if cut {
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
			w.Write([]byte(body[:len(body)/2]))
			w.(http.Flusher).Flush()
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
			return
		}
		fmt.Fprint(w, body)
	})
	mux.HandleFunc("/a/", func(w http.ResponseWriter, r *http.Request) { w.Write(audio("1")) })
	ls.Server = httptest.NewServer(mux)
	t.Cleanup(ls.Close)
	return ls
}

func (ls *longShow) set(n int, cut bool) {
	ls.mu.Lock()
	ls.n, ls.cut = n, cut
	ls.mu.Unlock()
}

// walk is From the Beginning's every page's titles, in order.
func walk(t *testing.T, l *Library, key string) []string {
	t.Helper()
	var out []string
	for off := 0; ; {
		ar, err := l.Archive(key, off, 40)
		if err != nil {
			t.Fatal(err)
		}
		if len(ar.Episodes) > 40 {
			t.Fatalf("page of %d", len(ar.Episodes))
		}
		for _, e := range ar.Episodes {
			out = append(out, e.Title)
		}
		if ar.Next == 0 {
			return out
		}
		off = ar.Next
	}
}

func inOrder(titles []string, from, to int) bool {
	if len(titles) != to-from+1 {
		return false
	}
	for i, s := range titles {
		if s != fmt.Sprintf("Episode %d", from+i) {
			return false
		}
	}
	return true
}

// Issue 2: a show of 1,201 episodes opens on its newest and From the Beginning on its first, every
// page on, into the cache's newest without a gap or one twice. An early episode downloaded stays
// found over refreshes and a restart, and nothing old downloads by itself.
func TestFromTheBeginning(t *testing.T) {
	ls, dir := newLongShow(t, 1201), t.TempDir()
	l := open(t, dir)
	si, err := l.Subscribe(context.Background(), ls.URL+"/feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	eps, _ := l.Episodes(si.Key)
	if len(eps) != MaxEpisodes || eps[0].Title != "Episode 1201" {
		t.Fatalf("%d episodes, newest %q", len(eps), eps[0].Title)
	}
	if _, err := l.Archive(si.Key, 0, 40); !errors.Is(err, ErrNotRead) {
		t.Fatal("not read yet:", err)
	}
	if err := l.ReadAll(context.Background(), si.Key); err != nil {
		t.Fatal(err)
	}
	ar, _ := l.Archive(si.Key, 0, 40)
	if ar.Total != 1201 || ar.First != 1 || ar.Partial || ar.Read.IsZero() || ar.Episodes[0].Title != "Episode 1" || ar.Next != 40 {
		t.Fatalf("first page: %+v", ar)
	}
	if got := walk(t, l, si.Key); !inOrder(got, 1, 1201) {
		t.Fatalf("%d: %q … %q", len(got), got[:3], got[len(got)-3:])
	}

	// Episode 1, downloaded; and 702, the oldest of the newest 500, on the card too.
	one := ar.Episodes[0]
	if one.OnCard || one.Job != nil || !strings.HasSuffix(one.Path, "2010-01-01 - Episode 1.mp3") {
		t.Fatalf("episode 1: %+v", one)
	}
	if err := l.Pin(si.Key, one.EID); err != nil {
		t.Fatal(err)
	}
	if _, err := l.DL.Queue(si.Key, one.EID); err != nil {
		t.Fatal(err)
	}
	old := eps[len(eps)-1]
	if _, err := l.DL.Queue(si.Key, old.EID); err != nil {
		t.Fatal(err)
	}
	l.DL.Start()
	waitFor(t, "the downloads", func() bool { return len(l.DL.Jobs()) == 0 })
	e1, err := l.Episode(si.Key, one.EID)
	if err != nil || !e1.OnCard || e1.Path != one.Path {
		t.Fatalf("downloaded: %+v %v", e1, err)
	}

	// Two new episodes, auto on: they download, no old one does; 702 ages out of the newest 500
	// but stays, as it's on the card.
	l.SetAuto(si.Key, true)
	ls.set(1203, false)
	if err := l.Refresh(context.Background(), si.Key); err != nil {
		t.Fatal(err)
	}
	for _, j := range l.DL.Jobs() {
		if j.Title != "Episode 1202" && j.Title != "Episode 1203" {
			t.Errorf("downloaded by itself: %s", j.Title)
		}
	}
	waitFor(t, "the new ones", func() bool { return len(l.DL.Jobs()) == 0 })
	if got := walk(t, l, si.Key); !inOrder(got, 1, 1203) {
		t.Fatalf("after new ones %d: %q", len(got), got[len(got)-3:])
	}
	d, _ := l.Downloaded()
	if len(d) != 4 {
		t.Fatalf("downloaded %d", len(d))
	}
	l.DL.Stop()

	l = open(t, dir) // restarted
	for _, e := range []EpisodeInfo{one, old} {
		got, err := l.Episode(si.Key, e.EID)
		if err != nil || !got.OnCard || got.Path != e.Path {
			t.Fatalf("after a restart, %s: %+v %v", e.Title, got, err)
		}
	}
	l.mu.Lock()
	kept := len(l.find(si.Key).c.Kept)
	l.mu.Unlock()
	if kept != 2 { // only what's on the card: the rest of the run stays in the file
		t.Fatalf("kept %d", kept)
	}
	eps, _ = l.Episodes(si.Key)
	if len(eps) != MaxEpisodes+2 || eps[0].Title != "Episode 1203" || eps[MaxEpisodes-1].Title != "Episode 704" ||
		eps[MaxEpisodes].Title != "Episode 702" || eps[MaxEpisodes+1].Title != "Episode 1" {
		// the newest 500 (704 to 1203), then the two kept
		t.Fatalf("%d episodes: %q, %q", len(eps), eps[0].Title, eps[MaxEpisodes].Title)
	}

	// Deleted, an old episode is let go at the next refresh; it is still in From the Beginning.
	if err := l.Delete(si.Key, one.EID); err != nil {
		t.Fatal(err)
	}
	ls.set(1204, false)
	l.Refresh(context.Background(), si.Key)
	if _, err := l.Episode(si.Key, one.EID); !errors.Is(err, ErrNoEpisode) {
		t.Errorf("deleted, still kept: %v", err)
	}
	if ar, _ := l.Archive(si.Key, 0, 1); ar.Episodes[0].Title != "Episode 1" || ar.Episodes[0].OnCard {
		t.Errorf("after delete: %+v", ar.Episodes)
	}

	// Unsubscribed, the file goes.
	l.Unsubscribe(si.Key)
	if _, err := l.scanAll(si.Key, func(int, []byte) bool { return true }); !errors.Is(err, ErrNotRead) {
		t.Errorf("file kept: %v", err)
	}
}

// A feed the cache holds whole lists the cache, oldest first, with nothing read. One cut short as it
// is read whole says so, and from which episode it starts.
func TestFromTheBeginningShortAndCut(t *testing.T) {
	ls, dir := newLongShow(t, 45), t.TempDir()
	l := open(t, dir)
	si, err := l.Subscribe(context.Background(), ls.URL+"/feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	ar, err := l.Archive(si.Key, 0, 40)
	if err != nil || !ar.Read.IsZero() || ar.Total != 45 || ar.First != 1 {
		t.Fatalf("%+v %v", ar, err)
	}
	if got := walk(t, l, si.Key); !inOrder(got, 1, 45) {
		t.Fatalf("%q", got)
	}

	ls.set(1201, false)
	l.Refresh(context.Background(), si.Key)
	ls.set(1201, true)
	if err := l.ReadAll(context.Background(), si.Key); err != nil {
		t.Fatal(err)
	}
	ar, _ = l.Archive(si.Key, 0, 40)
	if !ar.Partial || ar.First <= 1 || ar.Episodes[0].Title != fmt.Sprintf("Episode %d", ar.First) {
		t.Fatalf("cut: partial %v, first %d, %q", ar.Partial, ar.First, ar.Episodes[0].Title)
	}
	if got := walk(t, l, si.Key); !inOrder(got, ar.First, 1201) {
		t.Fatalf("cut %d: %q", len(got), got[:2])
	}
}

// A show's small cover is made once, again when the feed's cover changes, and goes with the show.
func TestArt(t *testing.T) {
	f, dir := newFake(t), t.TempDir()
	l := open(t, dir)
	si, err := l.Subscribe(context.Background(), f.URL+"/feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := l.Show(si.Key); s.Art != "" {
		t.Fatal("art before it is made")
	}
	if n := l.Art(context.Background()); n != 1 {
		t.Fatal(n)
	}
	s, _ := l.Show(si.Key)
	if b, err := os.ReadFile(s.Art); err != nil || len(b) == 0 || s.ArtOf != f.URL+"/art.jpg" {
		t.Fatalf("%+v %v", s, err)
	}
	if n := l.Art(context.Background()); n != 0 {
		t.Errorf("made again: %d", n)
	}
	l.mu.Lock()
	c := *l.find(si.Key).c
	c.Image = f.URL + "/art.jpg?v=2" // the feed's new cover
	l.find(si.Key).setCache(&c)
	l.mu.Unlock()
	if n := l.Art(context.Background()); n != 1 {
		t.Errorf("new cover: %d", n)
	}
	l.DL.Stop()
	if s, _ := open(t, dir).Show(si.Key); s.ArtOf != f.URL+"/art.jpg?v=2" { // kept with the feed
		t.Errorf("reopened: %+v", s)
	}
	l = open(t, dir)
	l.Unsubscribe(si.Key)
	if _, err := os.Stat(s.Art); !os.IsNotExist(err) {
		t.Errorf("art left: %v", err)
	}
}

// A read the app gives up on (stopping, Turn Off) is no feed: it neither replaces the whole feed
// read before nor saves the part it got as one cut short.
func TestReadAllCancelled(t *testing.T) {
	var stall atomic.Bool
	started := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<rss><channel><title>Stopped</title>`)
		for i := 30; i >= 1; i-- {
			fmt.Fprintf(w, `<item><title>Episode %d</title><guid>e%d</guid><enclosure url="http://x/%d.mp3" type="audio/mpeg"/></item>`, i, i, i)
			if stall.Load() && i == 10 {
				w.(http.Flusher).Flush()
				started <- struct{}{}
				<-r.Context().Done() // the rest never comes
				return
			}
		}
		fmt.Fprint(w, `</channel></rss>`)
	}))
	t.Cleanup(srv.Close)
	l := open(t, t.TempDir())
	si, err := l.Subscribe(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.ReadAll(context.Background(), si.Key); err != nil {
		t.Fatal(err)
	}
	stall.Store(true)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-started; time.Sleep(200 * time.Millisecond); cancel() }() // once the first episodes are in
	if err := l.ReadAll(ctx, si.Key); err == nil {
		t.Fatal("a cancelled read saved")
	}
	ar, err := l.Archive(si.Key, 0, 40)
	if err != nil || ar.Total != 30 || ar.Partial {
		t.Fatalf("the whole feed read before: %+v %v", ar, err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	go func() { <-started; time.Sleep(200 * time.Millisecond); cancel() }() // once the first episodes are in
	l.Refresh(ctx, si.Key)
	if s, _ := l.Show(si.Key); s.Episodes != 30 {
		t.Errorf("a cancelled refresh saved %d episodes", s.Episodes)
	}
}
