package other

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// blobDirs lists the local directories searched for resource blobs, in order:
// $OCTOPUSSY_BLOBS_DIR, blobs/ next to the executable, <game>/data/blobs
// (derived from gamepath.txt next to the executable), then blobs/ in the
// working directory. Blobs keep their store-relative paths (e.g.
// images/TacticalSims/unlockables/gadget_intel_shop_dart.png).
func (c *Handler) blobDirs() []string {
	var dirs []string

	if d := os.Getenv("OCTOPUSSY_BLOBS_DIR"); d != "" {
		dirs = append(dirs, d)
	}

	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(exeDir, "blobs"))

		if b, err := os.ReadFile(filepath.Join(exeDir, "gamepath.txt")); err == nil {
			gameExe := strings.TrimSpace(string(b))
			if gameExe != "" {
				gameRoot := filepath.Dir(filepath.Dir(gameExe))
				dirs = append(dirs, filepath.Join(gameRoot, "data", "blobs"))
			}
		}
	}

	return append(dirs, "blobs")
}

// findBlob resolves a store-relative blob path inside the local blob dirs.
func (c *Handler) findBlob(path string) (string, bool) {
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == "." || clean == "" || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", false
	}

	for _, dir := range c.blobDirs() {
		full := filepath.Join(dir, clean)
		if fi, err := os.Stat(full); err == nil && !fi.IsDir() {
			return full, true
		}
	}

	return "", false
}

// serveBlobCacheDb answers the bare blob URL request (blobconfig.bloburl) with
// a blobcache.json document when one is present next to the server or in the
// blob directory. The document is the blob cache database the client asks for.
func (c *Handler) serveBlobCacheDb(w http.ResponseWriter) bool {
	dirs := []string{"."}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	dirs = append(dirs, c.blobDirs()...)

	for _, dir := range dirs {
		b, err := os.ReadFile(filepath.Join(dir, "blobcache.json"))
		if err != nil {
			continue
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(b)
		return true
	}

	return false
}

func (c *Handler) handleResources(w http.ResponseWriter, r *http.Request) {
	path := r.PathValue("path")

	if path == "" && c.serveBlobCacheDb(w) {
		return
	}

	if full, ok := c.findBlob(path); ok {
		http.ServeFile(w, r, full)
		return
	}

	result := fmt.Sprintf(""+
		"<?xml version=\"1.0\" encoding=\"utf-8\"?>"+
		"<Error>"+
		"<Code>BlobNotFound</Code>"+
		"<Message>The specified blob does not exist: %s</Message>"+
		"</Error>",
		path,
	)

	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte(result))
}
