package backend

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/opencloud-eu/opencloud/services/proxy/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchProfilePhoto(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)
	tests := []struct {
		name        string
		status      int
		contentType string
		body        []byte
		wantErr     bool
	}{
		{name: "a png is returned as is", status: http.StatusOK, contentType: "image/png", body: png},
		{name: "a missing picture is an error", status: http.StatusNotFound, contentType: "text/plain", body: []byte("gone"), wantErr: true},
		{name: "an html page is not a picture", status: http.StatusOK, contentType: "text/html", body: []byte("<html>"), wantErr: true},
		{name: "an empty body is not a picture", status: http.StatusOK, contentType: "image/png", wantErr: true},
		{name: "an oversized picture is refused", status: http.StatusOK, contentType: "image/png", body: bytes.Repeat([]byte{1}, maxProfilePhotoBytes+1), wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write(tc.body)
			}))
			defer srv.Close()

			c := cs3backend{Options: Options{photoHTTPClient: srv.Client()}}
			photo, err := c.fetchProfilePhoto(context.Background(), srv.URL)
			if tc.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.body, photo)
		})
	}
}

func TestSyncProfilePhotoSkipsWithoutClaim(t *testing.T) {
	tests := []struct {
		name   string
		claim  string
		claims map[string]any
	}{
		{name: "no claim configured", claim: "", claims: map[string]any{"picture": "https://idp.example.com/a.png"}},
		{name: "claim absent", claim: "picture", claims: map[string]any{}},
		{name: "claim not a string", claim: "picture", claims: map[string]any{"picture": 42}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// No http client and no graph selector: any attempt to fetch or store would panic.
			c := cs3backend{Options: Options{autoProvisionClaims: config.AutoProvisionClaims{Picture: tc.claim}}}
			assert.NoError(t, c.SyncProfilePhoto(context.Background(), "token", tc.claims))
		})
	}
}
