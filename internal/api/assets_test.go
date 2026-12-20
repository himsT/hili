package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testManifest() *assetManifest {
	return &assetManifest{
		entryCSS: map[string]bool{"assets/index.css": true},
		chunks: map[string]viteManifestChunk{
			"index.html": {
				File:    "assets/index.js",
				IsEntry: true,
				Css:     []string{"assets/index.css"},
			},
			"src/pages/Watch.tsx": {
				File:           "assets/Watch.js",
				IsDynamicEntry: true,
				Imports:        []string{"index.html", "_Emoji.js"},
			},
			"_Emoji.js": {
				File:    "assets/Emoji.js",
				Imports: []string{"index.html"},
				Css:     []string{"assets/index.css", "assets/Emoji.css"},
			},
			"src/pages/Stats.tsx": {
				File:           "assets/Stats.js",
				IsDynamicEntry: true,
				Imports:        []string{"index.html"},
			},
		},
	}
}

func TestManifestPreloadsRouteChunks(t *testing.T) {
	m := testManifest()
	html := m.preloadHTML("/v/12")
	for _, want := range []string{
		`<link rel="modulepreload" crossorigin href="/assets/Watch.js">`,
		`<link rel="modulepreload" crossorigin href="/assets/Emoji.js">`,
		`<link rel="stylesheet" crossorigin href="/assets/Emoji.css">`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("preload HTML missing %q: %s", want, html)
		}
	}
	if strings.Contains(html, "/assets/index.js") || strings.Contains(html, "/assets/index.css") {
		t.Fatalf("entry assets should not be repeated: %s", html)
	}
	if got := m.preloadHTML("/v/12/stats"); !strings.Contains(got, "/assets/Stats.js") {
		t.Fatalf("stats preload = %s", got)
	}
	if got := m.preloadHTML("/"); got != "" {
		t.Fatalf("home is eagerly bundled, got preload %q", got)
	}
	if got := m.preloadHTML("/unknown"); got != "" {
		t.Fatalf("unknown route preload = %q", got)
	}
}

func TestRouteSourceCoversLazyPages(t *testing.T) {
	cases := map[string]string{
		"/rank":            "src/pages/Rank.tsx",
		"/publish/post":    "src/pages/PublishPost.tsx",
		"/publish/post/9":  "src/pages/PublishPost.tsx",
		"/publish/video/8": "src/pages/EditVideo.tsx",
		"/messages/2":      "src/pages/Messages.tsx",
		"/u/1":             "src/pages/Space.tsx",
		"/settings/":       "src/pages/Settings.tsx",
		"/admin/settings":  "src/pages/AdminSettings.tsx",
		"/verify-email":    "src/pages/VerifyEmail.tsx",
		"/v/7":             "src/pages/Watch.tsx",
		"/v/7/stats":       "src/pages/Stats.tsx",
		"/does-not-exist":  "",
		"/":                "",
	}
	for path, want := range cases {
		if got := routeSource(path); got != want {
			t.Fatalf("routeSource(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestLoadAssetManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".vite"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"src/pages/Watch.tsx":{"file":"assets/Watch.js","isDynamicEntry":true,"imports":["index.html"]},"index.html":{"file":"assets/index.js","isEntry":true}}`
	if err := os.WriteFile(filepath.Join(dir, ".vite", "manifest.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	m := loadAssetManifest(dir)
	if m == nil {
		t.Fatal("manifest not loaded")
	}
	if got := m.preloadHTML("/v/1"); !strings.Contains(got, "/assets/Watch.js") {
		t.Fatalf("preload = %q", got)
	}
	if loadAssetManifest(t.TempDir()) != nil {
		t.Fatal("missing manifest should return nil")
	}
}

func TestSafeAssetURLRejectsAmbiguousPaths(t *testing.T) {
	valid := map[string]string{
		"assets/Watch.js":   "/assets/Watch.js",
		"/assets/a-b_c.css": "/assets/a-b_c.css",
	}
	for input, want := range valid {
		if got := safeAssetURL(input); got != want {
			t.Errorf("safeAssetURL(%q) = %q, want %q", input, got, want)
		}
	}
	for _, input := range []string{
		"", "/", "//evil.example/x.js", "assets/../secret.js", "assets\\x.js",
		"javascript:alert(1)", "assets/x.js?y=1", "assets/x.js#y", "assets/x\ny.js", "assets/<x>.js",
	} {
		if got := safeAssetURL(input); got != "" {
			t.Errorf("safeAssetURL(%q) = %q, want empty", input, got)
		}
	}
}
