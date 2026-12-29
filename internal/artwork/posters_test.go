package artwork

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalPostersServeOnlySelectedFiles(t *testing.T) {
	root := useTempRoot(t)
	if list, err := Posters("wuwa"); err != nil || len(list) > 0 {
		t.Fatalf("missing: %v %v", list, err)
	}
	if _, err := Posters("../hsr"); err == nil {
		t.Fatal("unexpected game path")
	}
	game := filepath.Join(root, "posters", "wuwa")
	if err := os.MkdirAll(game, 0700); err != nil {
		t.Fatal(err)
	}
	data := pngBytes(t, 32, 18)
	file := writeFile(t, filepath.Join(game, "01-群星.png"), data)
	writeFile(t, filepath.Join(game, "focus.json"), []byte("{\"01-群星.png\":78}"))
	writeFile(t, filepath.Join(game, "untrusted.svg"), []byte("<svg></svg>"))
	writeFile(t, filepath.Join(game, "partial.jpg"), []byte("small"))
	list, err := Posters("wuwa")
	if err != nil || len(list) != 1 {
		t.Fatalf("list=%v err=%v", list, err)
	}
	p := list[0]
	if p.Name != "群星" || p.Focus != 78 || strings.Contains(p.URL, "群星") {
		t.Fatal(p)
	}
	handler := WithPosters(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	get := func(method, url string, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, url, nil))
		if w.Code != want {
			t.Fatalf("%s %s => %d", method, url, w.Code)
		}
		return w
	}
	w := get("GET", p.URL, 200)
	if !bytes.Equal(w.Body.Bytes(), data) || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("unexpected bytes or type")
	}
	if get("HEAD", p.URL, 200).Body.Len() != 0 {
		t.Fatal("HEAD returned content")
	}
	get("POST", p.URL, 404)
	get("GET", "/index.html", 204)
	for _, bad := range []string{"../hsr", "zzz", "%2e%2e", "unknown"} {
		get("GET", strings.Replace(p.URL, "wuwa", bad, 1), 404)
	}
	for _, bad := range []string{"../01-群星.png", "focus.json", "C:/secret.txt", p.ID + "/foo"} {
		get("GET", posterPrefix+"wuwa/"+bad, 404)
	}
	// The file might be replaced between listing and serving. Never trust its extension.
	writeFile(t, file, []byte("<html>not an image</html>"))
	get("GET", p.URL, 404)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	get("GET", p.URL, 404)
}

func TestPosterLimitsAndCropFallback(t *testing.T) {
	root := useTempRoot(t)
	game := filepath.Join(root, "posters", "zzz")
	if err := os.MkdirAll(game, 0700); err != nil {
		t.Fatal(err)
	}
	file := writeFile(t, filepath.Join(game, "00-size.png"), pngBytes(t, 2, 2))
	if err := os.Truncate(file, maxPosterBytes+1); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(game, "focus.json"), []byte("{\"01-test.png\":123}"))
	for i := 1; i <= maxPosters+1; i++ {
		writeFile(t, filepath.Join(game, fmt.Sprintf("%02d-test.png", i)), pngBytes(t, 4, 4))
	}
	list, err := Posters("zzz")
	if err != nil || len(list) != maxPosters || list[0].Focus != 50 || list[0].Name != "test" || list[0].ID == list[1].ID {
		t.Fatalf("invalid index %v err %v", list, err)
	}
}
