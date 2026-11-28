package immich

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"strings"
	"time"
)

const halfLifeDays = 30.0

type Asset struct {
	ID      string
	TakenAt time.Time
}

type assetDTO struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	FileCreatedAt string `json:"fileCreatedAt"`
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

// AlbumImages returns the IMAGE-type assets in the given album, skipping
// videos. Assets are fetched via /api/search/metadata (the album endpoint
// itself doesn't embed assets on this Immich API version), paginated via
// page/nextPage until exhausted.
func (c *Client) AlbumImages(albumID string) ([]Asset, error) {
	var images []Asset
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
			if a.Type != "IMAGE" {
				continue
			}
			images = append(images, Asset{
				ID:      a.ID,
				TakenAt: parseTime(a.FileCreatedAt),
			})
		}

		if parsed.Assets.NextPage == nil {
			break
		}
		page = parsed.Assets.NextPage
	}

	return images, nil
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// PickWeighted picks an asset at random, favoring ones taken more recently.
// Weight decays exponentially with a 30-day half-life, so last month's photos
// are strongly favored without ever fully excluding older ones.
func PickWeighted(assets []Asset, now time.Time) (Asset, bool) {
	if len(assets) == 0 {
		return Asset{}, false
	}

	weights := make([]float64, len(assets))
	var total float64
	for i, a := range assets {
		ageDays := now.Sub(a.TakenAt).Hours() / 24
		if ageDays < 0 {
			ageDays = 0
		}
		w := math.Pow(0.5, ageDays/halfLifeDays)
		weights[i] = w
		total += w
	}

	r := rand.Float64() * total
	for i, w := range weights {
		r -= w
		if r <= 0 {
			return assets[i], true
		}
	}
	return assets[len(assets)-1], true
}

// FetchPreview streams the asset's preview-resolution image bytes. The
// caller is responsible for closing the returned reader.
func (c *Client) FetchPreview(assetID string) (io.ReadCloser, string, error) {
	req, err := c.newRequest(http.MethodGet, "/api/assets/"+assetID+"/thumbnail?size=preview", nil)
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
