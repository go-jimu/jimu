// Package httpx fetches over HTTP.
package httpx

import "net/http"

// Get fetches url.
func Get(url string) (*http.Response, error) { return http.DefaultClient.Get(url) }
