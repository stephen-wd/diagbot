package ui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:static
var embedded embed.FS

const fallbackIndex = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>DiagBot UI Placeholder</title>
</head>
<body style="font-family: sans-serif; padding: 24px;">
  <h1>DiagBot UI placeholder</h1>
  <p>The embedded CSR bundle has not been generated yet.</p>
  <p>Run <code>npm run build</code> inside <code>web/</code> before compiling the Go binary for deployment.</p>
</body>
</html>`

func Handler() http.Handler {
	subtree, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err)
	}

	fileServer := http.FileServer(http.FS(subtree))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleanPath := path.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if cleanPath == "." || cleanPath == "/" {
			serveIndex(w, subtree)
			return
		}

		if _, err := fs.Stat(subtree, cleanPath); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}

		serveIndex(w, subtree)
	})
}

func serveIndex(w http.ResponseWriter, assets fs.FS) {
	body, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(fallbackIndex))
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
