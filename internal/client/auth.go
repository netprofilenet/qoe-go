package client

import (
	"io"
	"net/http"
)

// doGet performs an HTTP GET, injecting an Authorization header when token is non-empty.
func doGet(c *http.Client, url string, token string) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return c.Do(req)
}

// doPost performs an HTTP POST, injecting an Authorization header when token is non-empty.
func doPost(c *http.Client, url string, body io.Reader, contentType string, token string) (*http.Response, error) {
	req, err := http.NewRequest("POST", url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return c.Do(req)
}
