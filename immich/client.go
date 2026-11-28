package immich

import (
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
	ExifInfo      struct {
		DateTimeOriginal string `json:"dateTimeOriginal"`
	} `json:"exifInfo"`
}

type albumDTO struct {
	Assets []assetDTO `json:"assets"`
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

func (c *Client) newRequest(method, path string) (*http.Request, error) {
	req, err := http.NewRequest(method, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// AlbumImages returns the IMAGE-type assets in the given album, skipping videos.
func (c *Client) AlbumImages(albumID string) ([]Asset, error) {
	req, err := c.newRequest(http.MethodGet, "/api/albums/"+albumID)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("immich: album request failed: %s: %s", resp.Status, body)
	}

	var album albumDTO
	if err := json.NewDecoder(resp.Body).Decode(&album); err != nil {
		return nil, err
	}

	images := make([]Asset, 0, len(album.Assets))
	for _, a := range album.Assets {
		if a.Type != "IMAGE" {
			continue
		}
		images = append(images, Asset{
			ID:      a.ID,
			TakenAt: takenAt(a),
		})
	}
	return images, nil
}

func takenAt(a assetDTO) time.Time {
	if t, err := time.Parse(time.RFC3339, a.ExifInfo.DateTimeOriginal); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, a.FileCreatedAt); err == nil {
		return t
	}
	return time.Time{}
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
	req, err := c.newRequest(http.MethodGet, "/api/assets/"+assetID+"/thumbnail?size=preview")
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
