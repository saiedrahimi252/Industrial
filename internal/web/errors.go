package web

import (
	"log"
	"net/http"
)

// Error logs the internal error and writes a safe public message to the client.
func Error(w http.ResponseWriter, r *http.Request, status int, publicMsg string, err error) {
	if err != nil {
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	}
	http.Error(w, publicMsg, status)
}
