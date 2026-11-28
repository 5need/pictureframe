package routes

import (
	"net/http"
	"pictureframe/environment"
	"pictureframe/immich"
	"pictureframe/views"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
)

func Init(e *echo.Echo) {
	client := immich.NewClient(
		environment.EnvVar("IMMICH_URL"),
		environment.EnvVar("IMMICH_API_KEY"),
	)
	albumID := environment.EnvVar("IMMICH_ALBUM_ID")

	var excludedMu sync.Mutex
	excluded := map[string]struct{}{}

	e.GET("/", func(c echo.Context) error {
		return views.Base("sneed").Render(c.Request().Context(), c.Response().Writer)
	})

	e.GET("/random", func(c echo.Context) error {
		if failed := c.QueryParam("failed"); failed != "" {
			excludedMu.Lock()
			excluded[failed] = struct{}{}
			excludedMu.Unlock()
		}

		assets, err := client.AlbumAssets(albumID)
		if err != nil || len(assets) == 0 {
			return views.ImageError("Couldn't load image from Immich").Render(c.Request().Context(), c.Response().Writer)
		}

		excludedMu.Lock()
		candidates := make([]immich.Asset, 0, len(assets))
		for _, a := range assets {
			if _, skip := excluded[a.ID]; !skip {
				candidates = append(candidates, a)
			}
		}
		if len(candidates) == 0 {
			// Every asset in the album has failed this session; reset rather
			// than dead-ending the slideshow.
			for k := range excluded {
				delete(excluded, k)
			}
			candidates = assets
		}
		excludedMu.Unlock()

		asset, ok := immich.PickWeighted(candidates, time.Now())
		if !ok {
			return views.ImageError("Couldn't load image from Immich").Render(c.Request().Context(), c.Response().Writer)
		}

		if asset.Type == "VIDEO" {
			return views.RandomVideo("/immich-video/"+asset.ID, "/immich-image/"+asset.ID, asset.ID).
				Render(c.Request().Context(), c.Response().Writer)
		}

		src := "/immich-image/" + asset.ID
		if asset.IsGif {
			src = "/immich-original/" + asset.ID
		}
		return views.RandomImage(src).Render(c.Request().Context(), c.Response().Writer)
	})

	e.GET("/immich-image/:id", func(c echo.Context) error {
		body, contentType, err := client.FetchPreview(c.Param("id"))
		if err != nil {
			return c.NoContent(http.StatusBadGateway)
		}
		defer body.Close()

		return c.Stream(http.StatusOK, contentType, body)
	})

	e.GET("/immich-original/:id", func(c echo.Context) error {
		body, contentType, err := client.FetchOriginal(c.Param("id"))
		if err != nil {
			return c.NoContent(http.StatusBadGateway)
		}
		defer body.Close()

		return c.Stream(http.StatusOK, contentType, body)
	})

	e.GET("/immich-video/:id", func(c echo.Context) error {
		body, contentType, err := client.FetchVideoPlayback(c.Param("id"))
		if err != nil {
			return c.NoContent(http.StatusBadGateway)
		}
		defer body.Close()

		return c.Stream(http.StatusOK, contentType, body)
	})

	e.HTTPErrorHandler = func(err error, c echo.Context) {
		code := http.StatusInternalServerError
		if he, ok := err.(*echo.HTTPError); ok {
			code = he.Code
		}
		if code == http.StatusNotFound {
			c.String(http.StatusNotFound, "404 Not Found")
			return
		}
		e.DefaultHTTPErrorHandler(err, c)
	}
}
