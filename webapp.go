package main

import (
	"embed"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

//go:embed assets
var assets embed.FS

var (
	templateFuncs = template.FuncMap{
		"mod": func(i, j int) bool {
			return i%j == 0
		},
		"divide": func(a, b int) int {
			return a / b
		},
	}
	huesT        = must(loadTemplate("", "assets/index.html"))
	respacksT    = must(loadTemplate("Respack selector", "assets/layout.html", "assets/respacks.html"))
	respackInfoT = must(loadTemplate("Respack info", "assets/layout.html", "assets/respackinfo.html"))
	builtinR     = must(LoadRespackFS(assets, "assets/builtin"))
	builtinImgR  = must(LoadRespackFS(assets, "assets/builtin_image"))
)

func GetHandlers(respacks []*Respack) http.Handler {
	respackMap := make(map[string]*Respack)
	for _, respack := range respacks {
		respackMap[respack.ID] = respack
	}
	respackMap[builtinR.ID] = builtinR
	respackMap[builtinImgR.ID] = builtinImgR

	assets, _ := fs.Sub(assets, "assets")
	fs := http.FileServer(http.FS(assets))
	r := http.NewServeMux()

	r.HandleFunc("GET /css/{file}", fs.ServeHTTP)
	r.HandleFunc("GET /js/{file}", fs.ServeHTTP)
	r.HandleFunc("GET /fonts/{file}", fs.ServeHTTP)
	r.HandleFunc("GET /favicon.ico", fs.ServeHTTP)

	r.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		search := r.URL.Query().Get("search")
		respacks := filterRespacks(respacks, search)
		respacksT(w, r, &respacksView{
			Search:   search,
			Respacks: respacks,
		})
	})

	renderRespacks := func(w http.ResponseWriter, r *http.Request, respacks ...string) {
		images := 0
		for _, respackID := range respacks {
			if respack, ok := respackMap[respackID]; ok {
				images += respack.ImageCount()
			} else {
				http.Error(w, "Unknown respack: "+respackID, http.StatusNotFound)
				return
			}
		}
		if images == 0 {
			respacks = append(respacks, "builtin_image")
		}
		song, _ := strconv.Atoi(r.URL.Query().Get("song"))
		huesT(w, r, &huesConfig{
			Respacks:    respacks,
			DefaultSong: song,
			AutoPlay:    true,
		})
	}

	r.HandleFunc("GET /{respacks}/{$}", func(w http.ResponseWriter, r *http.Request) {
		respacks := strings.Split(r.PathValue("respacks"), ",")
		renderRespacks(w, r, respacks...)
	})

	r.HandleFunc("GET /custom/{$}", func(w http.ResponseWriter, r *http.Request) {
		respacks := strings.Split(r.URL.Query().Get("packs"), ",")
		renderRespacks(w, r, respacks...)
	})

	r.HandleFunc("POST /custom", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		if err := r.ParseForm(); err != nil || len(r.PostForm) == 0 {
			http.Error(w, "Invalid selection", http.StatusBadRequest)
			return
		}
		respacks := make([]string, 0, len(r.PostForm))
		for id := range r.PostForm {
			if respackMap[id] == nil || strings.ContainsAny(id, ",/") {
				http.Error(w, "Unknown respack", http.StatusBadRequest)
				return
			}
			respacks = append(respacks, url.PathEscape(id))
		}
		sort.Strings(respacks)
		http.Redirect(w, r, "/"+strings.Join(respacks, ",")+"/", http.StatusSeeOther)
	})

	r.HandleFunc("GET /respacks/{respack}/{filename}", func(w http.ResponseWriter, r *http.Request) {
		respackID := r.PathValue("respack")
		if respack, ok := respackMap[respackID]; ok {
			filename := r.PathValue("filename")
			contentType := resourceTypes[strings.ToLower(filepath.Ext(filename))]
			if contentType == "" {
				http.NotFound(w, r)
				return
			}
			f, err := respack.Open(filename)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			defer f.Close()
			w.Header().Set("Content-Type", contentType)
			io.Copy(w, f)
		} else {
			http.Error(w, "Not Found", http.StatusNotFound)
		}
	})

	r.HandleFunc("GET /respack-info/{respack}/{$}", func(w http.ResponseWriter, r *http.Request) {
		respackID := r.PathValue("respack")
		if respack, ok := respackMap[respackID]; ok {
			respackInfoT(w, r, respack)
		} else {
			http.Error(w, "Not Found", http.StatusNotFound)
		}
	})

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		r.ServeHTTP(w, req)
	})
}

var resourceTypes = map[string]string{
	".xml": "application/xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".mp3": "audio/mpeg", ".ogg": "audio/ogg", ".opus": "audio/ogg", ".wav": "audio/wav",
}

func filterRespacks(respacks []*Respack, query string) (results []*Respack) {
	if query == "" {
		return respacks
	}
	query = strings.ToLower(query)
outer:
	for _, rp := range respacks {
		for _, image := range rp.Images.Image {
			if strings.Contains(strings.ToLower(image.Name), query) ||
				strings.Contains(strings.ToLower(image.FullName), query) {
				results = append(results, rp)
				continue outer
			}
		}
		for _, song := range rp.Songs.Song {
			if strings.Contains(strings.ToLower(song.Name), query) ||
				strings.Contains(strings.ToLower(song.Title), query) {
				results = append(results, rp)
				continue outer
			}
		}
	}
	return
}

type respacksView struct {
	Search   string
	Respacks []*Respack
}

type huesConfig struct {
	Respacks    []string `json:"respack"`
	DefaultSong int      `json:"defaultSong"`
	AutoPlay    bool     `json:"autoPlay"`
}

type tmplView struct {
	Title string
	Base  string
	Data  any
}

func getView(r *http.Request, title string, data any) *tmplView {
	view := &tmplView{
		Title: title,
		Base:  "/",
		Data:  data,
	}
	if slashes := strings.Count(r.URL.Path, "/"); slashes > 1 {
		view.Base = strings.Repeat("../", slashes-1)
	}
	return view
}

func loadTemplate(title string, filenames ...string) (func(w http.ResponseWriter, r *http.Request, data any), error) {
	t := template.New("").Funcs(templateFuncs)
	for _, filename := range filenames {
		bytes, err := assets.ReadFile(filename)
		if err != nil {
			return nil, err
		}
		t, err = t.Parse(string(bytes))
		if err != nil {
			return nil, err
		}
	}
	return func(w http.ResponseWriter, r *http.Request, data any) {
		if r.Header.Get("HX-Request") != "" {
			t.ExecuteTemplate(w, "content", data)
		} else {
			view := getView(r, title, data)
			t.Execute(w, view)
		}
	}, nil
}

func must[T any](t T, err error) T {
	if err != nil {
		panic(err)
	}
	return t
}
