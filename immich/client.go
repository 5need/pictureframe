package immich

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const recentWindow = 365 * 24 * time.Hour

type Asset struct {
	ID      string
	Type    string // "IMAGE" or "VIDEO"
	IsGif   bool
	TakenAt time.Time
}

type assetDTO struct {
	ID               string `json:"id"`
	Type             string `json:"type"`
	OriginalFileName string `json:"originalFileName"`
	FileCreatedAt    string `json:"fileCreatedAt"`
}

type searchMetadataResponse struct {
	Assets struct {
		Items    []assetDTO `json:"items"`
		NextPage any        `json:"nextPage"`
	} `json:"assets"`
}

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) newRequest(method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// AlbumAssets returns the IMAGE and VIDEO assets in the given album (photos,
// animated GIFs, and video clips; anything else Immich reports is skipped).
// Assets are fetched via /api/search/metadata (the album endpoint itself
// doesn't embed assets on this Immich API version), paginated via
// page/nextPage until exhausted.
func (c *Client) AlbumAssets(albumID string) ([]Asset, error) {
	var assets []Asset
	var page any

	for pagesFetched := 0; pagesFetched < 1000; pagesFetched++ {
		reqBody := map[string]any{"albumIds": []string{albumID}}
		if page != nil {
			reqBody["page"] = page
		}

		encoded, err := json.Marshal(reqBody)
		if err != nil {
			return nil, err
		}

		req, err := c.newRequest(http.MethodPost, "/api/search/metadata", bytes.NewReader(encoded))
		if err != nil {
			return nil, err
		}

		resp, err := c.http.Do(req)
		if err != nil {
			return nil, err
		}

		if resp.StatusCode != http.StatusOK {
			respBody, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			return nil, fmt.Errorf("immich: search/metadata request failed: %s: %s", resp.Status, respBody)
		}

		var parsed searchMetadataResponse
		err = json.NewDecoder(resp.Body).Decode(&parsed)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}

		for _, a := range parsed.Assets.Items {
			if a.Type != "IMAGE" && a.Type != "VIDEO" {
				continue
			}
			assets = append(assets, Asset{
				ID:      a.ID,
				Type:    a.Type,
				IsGif:   strings.HasSuffix(strings.ToLower(a.OriginalFileName), ".gif"),
				TakenAt: parseTime(a.FileCreatedAt),
			})
		}

		if parsed.Assets.NextPage == nil {
			break
		}
		page = numericPage(parsed.Assets.NextPage)
	}

	return assets, nil
}

// numericPage coerces Immich's nextPage value (returned as a JSON string,
// e.g. "2") into a number, since the search/metadata endpoint rejects a page
// param sent back as a string.
func numericPage(v any) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return v
	}
	return n
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// PickWeighted picks an asset at random. Half the time it's a uniform pick
// across the whole set; half the time it's restricted to assets taken within
// the last 12 months (falling back to the whole set if none qualify).
func PickWeighted(assets []Asset, now time.Time) (Asset, bool) {
	if len(assets) == 0 {
		return Asset{}, false
	}

	pool := assets
	if rand.Float64() < 0.5 {
		cutoff := now.Add(-recentWindow)
		recent := make([]Asset, 0, len(assets))
		for _, a := range assets {
			if a.TakenAt.After(cutoff) {
				recent = append(recent, a)
			}
		}
		if len(recent) > 0 {
			pool = recent
		}
	}

	return pool[rand.Intn(len(pool))], true
}

// FetchPreview streams the asset's preview-resolution image bytes (also
// usable as a video's poster thumbnail). The caller is responsible for
// closing the returned reader.
func (c *Client) FetchPreview(assetID string) (io.ReadCloser, string, error) {
	return c.fetch("/api/assets/" + assetID + "/thumbnail?size=preview")
}

// FetchOriginal streams the asset's original file bytes unmodified. Used for
// GIFs, since Immich's thumbnail endpoint flattens them to a static preview
// and only the original retains the animation.
func (c *Client) FetchOriginal(assetID string) (io.ReadCloser, string, error) {
	return c.fetch("/api/assets/" + assetID + "/original")
}

// FetchVideoPlayback streams a browser-playable rendition of a video asset.
func (c *Client) FetchVideoPlayback(assetID string) (io.ReadCloser, string, error) {
	return c.fetch("/api/assets/" + assetID + "/video/playback")
}

func (c *Client) fetch(path string) (io.ReadCloser, string, error) {
	req, err := c.newRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, "", err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", err
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return nil, "", fmt.Errorf("immich: asset request failed: %s: %s", resp.Status, body)
	}

	return resp.Body, resp.Header.Get("Content-Type"), nil
}
