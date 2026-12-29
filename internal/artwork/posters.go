package artwork

// 本机海报与原有的手动封面并存。按需向本地 WebView 提供图片，
// 不把多张原图作为 base64 塞进绑定响应，也不改写用户的原图。
import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	posterPrefix   = "/local-posters/"
	maxPosterBytes = 8 << 20
	maxPosters     = 32
)

type Poster struct {
	Focus int    `json:"focus"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	file  string
}

func posterRoot(game string) (*os.Root, error) {
	switch game {
	case "hsr", "genshin", "zzz", "wuwa":
	default:
		return nil, ErrInvalid
	}
	d, err := dir()
	if err != nil {
		return nil, err
	}
	r, err := os.OpenRoot(d)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.OpenRoot(filepath.Join("posters", game))
}

func Posters(game string) ([]Poster, error) {
	r, err := posterRoot(game)
	if errors.Is(err, os.ErrNotExist) {
		return []Poster{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return posterIndex(r, game)
}

func posterIndex(r *os.Root, game string) ([]Poster, error) {
	entries, err := fs.ReadDir(r.FS(), ".")
	if err != nil {
		return nil, err
	}
	// Optional horizontal focal points for portrait library tiles.
	var focus map[string]int
	if f, err := r.Open("focus.json"); err == nil {
		if st, e := f.Stat(); e == nil && st.Mode().IsRegular() && st.Size() <= 32<<10 {
			if json.NewDecoder(io.LimitReader(f, 32<<10)).Decode(&focus) != nil {
				focus = nil
			}
		}
		f.Close()
	}
	out := []Poster{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		filename := entry.Name()
		ext := filepath.Ext(filename)
		switch strings.ToLower(ext) {
		case ".jpg", ".jpeg", ".png", ".webp":
		default:
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() < 12 || info.Size() > maxPosterBytes {
			continue
		}
		name := strings.TrimSuffix(filename, ext)
		if len(name) > 3 && name[2] == '-' && name[0] >= '0' && name[0] <= '9' && name[1] >= '0' && name[1] <= '9' {
			name = name[3:]
		}
		digest := sha256.Sum256([]byte(filename))
		id := fmt.Sprintf("%x", digest[:12])
		url := fmt.Sprintf("%s%s/%s?v=%x-%x", posterPrefix, game, id, info.ModTime().UnixNano(), info.Size())
		x, ok := focus[filename]
		if !ok || x < 0 || x > 100 {
			x = 50
		}
		out = append(out, Poster{Focus: x, ID: id, Name: name, URL: url, file: filename})
		if len(out) == maxPosters {
			break
		}
	}
	return out, nil
}

// Only file IDs from the current game's index are routable. os.Root also
// constrains symlinks and junctions when opening the selected entry.
func WithPosters(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, posterPrefix)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		game, id, ok := strings.Cut(rest, "/")
		if !ok || len(id) != 24 || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		root, err := posterRoot(game)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer root.Close()
		posters, err := posterIndex(root, game)
		if err == nil {
			for _, p := range posters {
				if p.ID == id && servePoster(root, p, w, r) {
					return
				}
			}
		}
		http.NotFound(w, r)
	})
}

func servePoster(root *os.Root, p Poster, w http.ResponseWriter, r *http.Request) bool {
	f, err := root.Open(p.file)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxPosterBytes {
		return false
	}
	var head [12]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return false
	}
	_, mime, ok := detect(head[:])
	if !ok || mime == "image/gif" {
		return false
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-cache")
	http.ServeContent(w, r, p.ID, info.ModTime(), f)
	return true
}
