package home

import (
	"context"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// A station that names its songs in its own stream has them shown, though its service knows nothing of
// it; words that are no song (a slogan) show as a line alone, and its bare name as nothing.
func TestAStationsSongComesFromItsStream(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	setMetaMedia(t, func() (bool, bool) { return true, false }, func() bool { return true })
	song := ""
	old := mediaSong
	mediaSong = func() string { return song }
	t.Cleanup(func() { mediaSong = old })

	const station = "Eska Warszawa"
	f := &Feature{metaPoke: make(chan struct{}, 2)}
	f.buildRadioSensors()
	f.urlName = station
	// Followed already, and not found on any service: nothing there is asked.
	f.meta = meta{station: station}

	song = "ESKA Warszawa: Vito Bambino - Mimo Najlepszych Chęci"
	f.refreshMeta(context.Background())
	if r := f.Radio(); r.Artist != "Vito Bambino" || r.Title != "Mimo Najlepszych Chęci" {
		t.Fatalf("Radio() = artist %q, title %q, want the song from the stream", r.Artist, r.Title)
	}
	if got := f.radioArtistTxt.Get(); got != "Vito Bambino" {
		t.Errorf("radio_artist sensor = %q", got)
	}

	song = "ESKA Warszawa - Hity na czasie"
	f.refreshMeta(context.Background())
	if r := f.Radio(); r.Artist != "" || r.Title != "Hity na czasie" {
		t.Errorf("Radio() = artist %q, title %q for the station's slogan, want it alone", r.Artist, r.Title)
	}

	song = "ESKA Warszawa"
	f.refreshMeta(context.Background())
	if r := f.Radio(); r.Artist != "" || r.Title != "" {
		t.Errorf("Radio() = artist %q, title %q for the station's bare name, want none", r.Artist, r.Title)
	}
}

// A station that names a new song with every second of its stream is looked at every five seconds, and the
// last name it gave is the one shown.
func TestAStationCannotHurryTheSongLoop(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	setMetaMedia(t, func() (bool, bool) { return true, false }, func() bool { return true })
	synctest.Test(t, func(t *testing.T) {
		var looks, song atomic.Int64
		oldSong, oldListen := mediaSong, listenSong
		defer func() { mediaSong, listenSong = oldSong, oldListen }()
		mediaSong = func() string { looks.Add(1); return fmt.Sprintf("Artist - Song %d", song.Load()) }
		var tell func(string)
		listenSong = func(fn func(string)) func() { tell = fn; return func() {} }

		f := &Feature{metaPoke: make(chan struct{}, 2)}
		f.buildRadioSensors()
		f.urlName = "Station"
		f.meta = meta{station: "Station"}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { f.metaLoop(ctx); close(done) }()
		synctest.Wait()

		looks.Store(0)
		for range 100 { // ten seconds
			song.Add(1)
			tell("")
			time.Sleep(100 * time.Millisecond)
		}
		if n := looks.Load(); n > 3 {
			t.Errorf("looked %d times in ten seconds", n)
		}
		time.Sleep(metaSongEvery)
		synctest.Wait()
		if r := f.Radio(); r.Title != "Song 100" {
			t.Errorf("title %q, want the last song named", r.Title)
		}
		cancel()
		<-done
	})
}
