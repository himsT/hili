package api

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
)

type viteManifestChunk struct {
	File           string   `json:"file"`
	Name           string   `json:"name"`
	Src            string   `json:"src"`
	IsEntry        bool     `json:"isEntry"`
	IsDynamicEntry bool     `json:"isDynamicEntry"`
	Imports        []string `json:"imports"`
	Css            []string `json:"css"`
}

type assetManifest struct {
	chunks   map[string]viteManifestChunk
	entryCSS map[string]bool
}

func loadAssetManifest(staticDir string) *assetManifest {
	if staticDir == "" {
		return nil
	}
	var raw []byte
	var err error
	for _, name := range []string{filepath.Join(".vite", "manifest.json"), "manifest.json"} {
		raw, err = os.ReadFile(filepath.Join(staticDir, name))
		if err == nil {
			break
		}
	}
	if err != nil || len(raw) == 0 {
		return nil
	}
	var chunks map[string]viteManifestChunk
	if err := json.Unmarshal(raw, &chunks); err != nil {
		return nil
	}
	entryCSS := make(map[string]bool)
	for _, chunk := range chunks {
		if chunk.IsEntry {
			for _, css := range chunk.Css {
				entryCSS[css] = true
			}
		}
	}
	return &assetManifest{chunks: chunks, entryCSS: entryCSS}
}

// routeSource maps a browser path to the lazy page module in the Vite manifest.
func routeSource(path string) string {
	path = strings.TrimSuffix(path, "/")
	if path == "" {
		return ""
	}
	switch path {
	case "/rank":
		return "src/pages/Rank.tsx"
	case "/publish":
		return "src/pages/Publish.tsx"
	case "/publish/post":
		return "src/pages/PublishPost.tsx"
	case "/v":
		return ""
	case "/settings":
		return "src/pages/Settings.tsx"
	case "/messages":
		return "src/pages/Messages.tsx"
	case "/me":
		return "src/pages/Me.tsx"
	case "/history":
		return "src/pages/History.tsx"
	case "/library":
		return "src/pages/Library.tsx"
	case "/notifications":
		return "src/pages/Notifications.tsx"
	case "/about":
		return "src/pages/About.tsx"
	case "/admin":
		return "src/pages/Admin.tsx"
	case "/admin/settings":
		return "src/pages/AdminSettings.tsx"
	case "/login":
		return "src/pages/Login.tsx"
	case "/register":
		return "src/pages/Register.tsx"
	case "/forgot-password":
		return "src/pages/ForgotPassword.tsx"
	case "/reset-password":
		return "src/pages/ResetPassword.tsx"
	case "/verify-email":
		return "src/pages/VerifyEmail.tsx"
	case "/setup":
		return "src/pages/Setup.tsx"
	}
	switch {
	case strings.HasPrefix(path, "/messages/"):
		return "src/pages/Messages.tsx"
	case strings.HasPrefix(path, "/publish/post/"):
		return "src/pages/PublishPost.tsx"
	case strings.HasPrefix(path, "/publish/video/"):
		return "src/pages/EditVideo.tsx"
	case strings.HasPrefix(path, "/v/"):
		if strings.HasSuffix(path, "/stats") {
			return "src/pages/Stats.tsx"
		}
		return "src/pages/Watch.tsx"
	case strings.HasPrefix(path, "/u/"):
		return "src/pages/Space.tsx"
	}
	return ""
}

func safeAssetURL(file string) string {
	file = strings.TrimPrefix(file, "/")
	if file == "" || strings.HasPrefix(file, "/") || strings.Contains(file, "..") ||
		strings.ContainsAny(file, "\"'<>\\:?# \t\r\n") {
		return ""
	}
	for _, r := range file {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return "/" + file
}

// preloadHTML returns modulepreload/stylesheet links for the lazy route module
// matching path, so a deep link starts fetching the route chunk while the main
// bundle is still downloading instead of waiting for React to boot.
func (m *assetManifest) preloadHTML(path string) string {
	if m == nil {
		return ""
	}
	src := routeSource(path)
	if src == "" {
		return ""
	}
	if _, ok := m.chunks[src]; !ok {
		return ""
	}
	var links strings.Builder
	seenKeys := make(map[string]bool)
	seenFiles := make(map[string]bool)
	var cssSeen = make(map[string]bool)
	var visit func(key string)
	visit = func(key string) {
		if seenKeys[key] {
			return
		}
		seenKeys[key] = true
		chunk, ok := m.chunks[key]
		if !ok {
			return
		}
		if !chunk.IsEntry && chunk.File != "" && !seenFiles[chunk.File] {
			if url := safeAssetURL(chunk.File); url != "" {
				seenFiles[chunk.File] = true
				fmt.Fprintf(&links, `<link rel="modulepreload" crossorigin href="%s">`, html.EscapeString(url))
			}
		}
		if !chunk.IsEntry {
			for _, css := range chunk.Css {
				if m.entryCSS[css] || cssSeen[css] {
					continue
				}
				if url := safeAssetURL(css); url != "" {
					cssSeen[css] = true
					fmt.Fprintf(&links, `<link rel="stylesheet" crossorigin href="%s">`, html.EscapeString(url))
				}
			}
		}
		for _, imp := range chunk.Imports {
			visit(imp)
		}
	}
	visit(src)
	return links.String()
}
