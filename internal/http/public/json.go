package public

import (
	"encoding/json"
	"net/http"
)

func ReadJSON(r *http.Request, value any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func readJSON(r *http.Request, value any) error {
	return ReadJSON(r, value)
}
