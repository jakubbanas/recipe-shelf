package handler

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	ytdlp "github.com/lrstanley/go-ytdlp"
)

var (
	ytdlpVersionOnce  sync.Once
	ytdlpVersionCache string
)

func getYtdlpVersion() string {
	ytdlpVersionOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		res, err := ytdlp.New().Version(ctx)
		if err == nil && res != nil {
			ytdlpVersionCache = strings.TrimSpace(res.Stdout)
		}
	})
	return ytdlpVersionCache
}

// VersionResponse is the response envelope for system versions.
type VersionResponse struct {
	Ytdlp string `json:"ytdlp"`
}

// SetYtdlpVersionFn overrides the version lookup for testing.
func (h *Handler) SetYtdlpVersionFn(fn func() string) {
	h.ytdlpVersionFn = fn
}

// Version godoc
// @Summary      Get system and tooling versions
// @Tags         system
// @Produce      json
// @Success      200  {object}  VersionResponse
// @Router       /version [get]
func (h *Handler) Version(w http.ResponseWriter, r *http.Request) {
	ver := ""
	if h.ytdlpVersionFn != nil {
		ver = h.ytdlpVersionFn()
	} else {
		ver = getYtdlpVersion()
	}
	writeJSON(w, http.StatusOK, VersionResponse{Ytdlp: ver})
}
