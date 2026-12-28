package transcribe

import "net/http"

// UseTestSource points s at a test server with its own list of models.
func UseTestSource(s *Store, baseURL string, client *http.Client, models ...Model) {
	s.baseURL, s.client, s.models = baseURL, client, models
}
