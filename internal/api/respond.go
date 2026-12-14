package api

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"hili/internal/app"
)

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, errorBody{Error: errorPayload{Code: code, Message: message}})
}

func unauthorized(c *gin.Context) {
	// One message for missing token, bad signature, wrong key and disabled
	// account. Callers learn nothing about which part failed.
	fail(c, http.StatusUnauthorized, "unauthorized", "Unauthorized")
}

func forbidden(c *gin.Context) {
	fail(c, http.StatusForbidden, "forbidden", "Forbidden")
}

func internal(c *gin.Context, err error) {
	log.Printf("%s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	fail(c, http.StatusInternalServerError, "internal", "Something went wrong")
}

func handleErr(c *gin.Context, err error) {
	var v *app.ValidationError
	switch {
	case errors.As(err, &v):
		code := v.Code
		status := http.StatusBadRequest
		switch code {
		case "":
			code = "invalid"
		case "no_formats":
			status = http.StatusUnprocessableEntity
		case "parse_timeout":
			status = http.StatusGatewayTimeout
		}
		fail(c, status, code, v.Message)
	case errors.Is(err, app.ErrUnauthorized):
		unauthorized(c)
	case errors.Is(err, app.ErrForbidden):
		forbidden(c)
	case errors.Is(err, app.ErrNotFound):
		fail(c, http.StatusNotFound, "not_found", "Not found")
	case errors.Is(err, app.ErrConflict), errors.Is(err, app.ErrSetupDone):
		fail(c, http.StatusConflict, "conflict", "Already completed")
	default:
		internal(c, err)
	}
}
