package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/thepeacockproject/Octopussy/internal/api/shared"
)

type getBlobOfflineCacheDatabaseDiffRequest struct {
	ProductVersion string `json:"productVersion"`
}

// blobDiff returns the blob paths the client should (re)download from the blob
// store, read from a blobdiff.json next to the server (working directory or
// executable directory). Returns nil when no such file exists.
func blobDiff() []string {
	dirs := []string{"."}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}

	for _, dir := range dirs {
		b, err := os.ReadFile(filepath.Join(dir, "blobdiff.json"))
		if err != nil {
			continue
		}

		var paths []string
		if json.Unmarshal(b, &paths) == nil {
			return paths
		}
	}

	return nil
}

func (c *Handler) handleGetBlobOfflineCacheDatabaseDiff(w http.ResponseWriter, r *http.Request) {
	body, ok := shared.ParseBody[getBlobOfflineCacheDatabaseDiffRequest](r)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// Game 1.4 expects the blob cache database diff: a JSON array of blob
	// paths (like Peacock's GetBlobOfflineCacheDatabaseDiff) that the client
	// then fetches from the blob store.
	if paths := blobDiff(); paths != nil {
		c.WriteJSON(w, http.StatusOK, paths)
		return
	}

	c.WriteJSON(w, http.StatusOK, fmt.Sprintf("Unknown product version %s", body.ProductVersion))
}
