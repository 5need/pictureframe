package routes

import (
	"net/http"
	"pictureframe/environment"
	"pictureframe/immich"
	"pictureframe/views"
	"time"

	"github.com/labstack/echo/v4"
)

func Init(e *echo.Echo) {
	client := immich.NewClient(
		environment.EnvVar("IMMICH_URL"),
		environment.EnvVar("IMMICH_API_KEY"),
	)
	albumID := environment.EnvVar("IMMICH_ALBUM_ID")

	e.GET("/", func(c echo.Context) error {
		return views.Base("sneed").Render(c.Request().Context(), c.Response().Writer)
	})

	e.GET("/random", func(c echo.Context) error {
		images, err := client.AlbumImages(albumID)
		if err != nil || len(images) == 0 {
			return views.ImageError("Couldn't load image from Immich").Render(c.Request().Context(), c.Response().Writer)
		}

		asset, ok := immich.PickWeighted(images, time.Now())
		if !ok {
			return views.ImageError("Couldn't load image from Immich").Render(c.Request().Context(), c.Response().Writer)
		}

		return views.RandomImage("/immich-image/" + asset.ID).Render(c.Request().Context(), c.Response().Writer)
	})

	e.GET("/immich-image/:id", func(c echo.Context) error {
		body, contentType, err := client.FetchPreview(c.Param("id"))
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
