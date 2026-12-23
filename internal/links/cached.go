package links

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// cachedAtOnce is how many releases one question to TorBox names.
const cachedAtOnce = 80

// Cached is which of these releases (infohashes) TorBox has ready to play
// at once.
func (c Checker) Cached(ctx context.Context, hashes []string) (map[string]bool, error) {
	base := c.TorBox
	if base == "" {
		base = TorBoxAPI
	}
	have := map[string]bool{}
	for some := range slices.Chunk(hashes, cachedAtOnce) {
		q := url.Values{"format": {"object"}, "list_files": {"false"}, "hash": {strings.Join(some, ",")}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/api/torrents/checkcached?"+q.Encode(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.TorBoxKey)
		var res struct {
			Success bool            `json:"success"`
			Data    json.RawMessage `json:"data"`
		}
		if err := c.do(req, "TorBox", &res); err != nil {
			return nil, err
		}
		if !res.Success {
			return nil, errors.New("TorBox didn't say what it has ready")
		}
		byHash := map[string]json.RawMessage{}
		if json.Unmarshal(res.Data, &byHash) != nil { // none ready can come as null or a list
			var list []struct {
				Hash string `json:"hash"`
			}
			if err := json.Unmarshal(res.Data, &list); err != nil {
				return nil, errors.New("TorBox's answer wasn't readable")
			}
			for _, t := range list {
				have[strings.ToLower(t.Hash)] = true
			}
		}
		for h := range byHash {
			have[strings.ToLower(h)] = true
		}
	}
	return have, nil
}
