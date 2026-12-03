package handlers

import (
	"errors"
	"net/http"

	gosazhttp "github.com/gosaz-dev/gosaz/server"
)

type publicServiceError struct {
	err     error
	status  int
	message string
}

// sendServiceError only exposes explicitly classified errors to clients.
func sendServiceError(w http.ResponseWriter, err error, known ...publicServiceError) {
	for _, item := range known {
		if errors.Is(err, item.err) {
			gosazhttp.SendError(w, item.status, item.message)
			return
		}
	}
	gosazhttp.SendError(w, http.StatusInternalServerError, "Internal server error")
}
