package main

import (
	"io"
	"io/fs"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoutes(t *testing.T) {
	handler := GetHandlers(nil)
	for _, tc := range []struct {
		path, contains string
		status         int
	}{
		{"/", "No results!", 200},
		{"/js/hues.js", "hues", 200},
		{"/builtin/", "builtin_image", 200},
		{"/custom/?packs=builtin,builtin_image", "huesConfig", 200},
		{"/respack-info/builtin/", "Hues", 200},
		{"/respacks/builtin/hues.xml", "<hues", 200},
		{"/respacks/builtin_image/Default.png", "PNG", 200},
		{"/missing/", "", 404},
		{"/builtin/extra", "", 404},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
			if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.contains) || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("got %d, expected %d and %q with nosniff", w.Code, tc.status, tc.contains)
			}
		})
	}
}

func TestSelection(t *testing.T) {
	handler := GetHandlers(nil)
	for _, tc := range []struct {
		body     string
		status   int
		location string
	}{
		{"builtin_image=on&builtin=on", 303, "/builtin,builtin_image/"},
		{"unknown=on", 400, ""},
		{"", 400, ""},
		{"builtin=" + strings.Repeat("x", 32<<10), 400, ""},
	} {
		r := httptest.NewRequest("POST", "/custom", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status || w.Header().Get("Location") != tc.location {
			t.Errorf("got %d with location %q, want %d %q", w.Code, w.Header().Get("Location"), tc.status, tc.location)
		}
	}
}

func TestLegacyMetadata(t *testing.T) {
	rp := &Respack{fileHandlers: make(map[string]func() (fs.File, error))}
	if err := rp.unmarshal(strings.NewReader(`<songs><song name="loop"><title>A & B &amp; C</title><charsPerBeat>6.65625</charsPerBeat></song></songs>`)); err != nil {
		t.Fatal(err)
	}
	if rp.Songs.Song[0].Title != "A & B & C" {
		t.Fatal("incorrect title")
	}
	f, err := rp.Open("songs.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil || !strings.Contains(string(data), "A &amp; B &amp; C") {
		t.Fatalf("invalid served metadata %s: %v", data, err)
	}
	if err := rp.unmarshal(strings.NewReader(`<images><image name="frame"><frameDuration>83,83</frameDuration></image></images>`)); err != nil {
		t.Fatal(err)
	}
}

func TestPackFiles(t *testing.T) {
	pack := &Respack{ID: "mix+1", fileHandlers: make(map[string]func() (fs.File, error))}
	open := func() (fs.File, error) { return &byteFile{reader: strings.NewReader("sample")}, nil }
	pack.fileHandlers["a+b %.mp3"] = open
	pack.fileHandlers["other.html"] = open
	handler := GetHandlers([]*Respack{pack})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/respacks/mix+1/a%2Bb%20%25.mp3", nil))
	if w.Code != 200 || w.Body.String() != "sample" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Errorf("unexpected media response %d %v", w.Code, w.Header())
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/respacks/mix+1/other.html", nil))
	if w.Code != 404 {
		t.Errorf("unexpected file type returned %d", w.Code)
	}
}

func TestMetadataLimit(t *testing.T) {
	rp := &Respack{fileHandlers: make(map[string]func() (fs.File, error))}
	if err := rp.unmarshal(strings.NewReader("<info>" + strings.Repeat(" ", 4<<20) + "</info>")); err == nil {
		t.Fatal("accepted oversized metadata")
	}
}
