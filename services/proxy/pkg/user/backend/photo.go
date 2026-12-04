package backend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Keycloak serves avatars up to 512px; anything larger is not a profile picture.
const maxProfilePhotoBytes = 4 << 20

var errPhotoNotImage = errors.New("profile picture is not an image")

// SyncProfilePhoto stores the picture the identity provider advertises as the user's profile photo. The picture claim is
// a URL; the image is fetched anonymously and written through the graph service as the user, so the same path the
// account page uses. A missing claim is not an error, an unreachable or non-image URL is.
func (c cs3backend) SyncProfilePhoto(ctx context.Context, token string, claims map[string]any) error {
	if c.autoProvisionClaims.Picture == "" {
		return nil
	}
	url, _ := claims[c.autoProvisionClaims.Picture].(string)
	if url == "" {
		return nil
	}

	photo, err := c.fetchProfilePhoto(ctx, url)
	if err != nil {
		return fmt.Errorf("fetching the profile picture from %q: %w", url, err)
	}

	lgClient, err := c.setupLibregraphClient(ctx, token)
	if err != nil {
		return err
	}
	resp, err := lgClient.MePhotoApi.UpdateOwnUserPhotoPut(ctx).Body(bytes.NewReader(photo)).Execute()
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		return fmt.Errorf("storing the profile photo via libregraph: %w", err)
	}
	return nil
}

func (c cs3backend) fetchProfilePhoto(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := c.photoHTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		return nil, errPhotoNotImage
	}
	photo, err := io.ReadAll(io.LimitReader(resp.Body, maxProfilePhotoBytes+1))
	if err != nil {
		return nil, err
	}
	if len(photo) > maxProfilePhotoBytes {
		return nil, fmt.Errorf("profile picture exceeds %d bytes", maxProfilePhotoBytes)
	}
	if len(photo) == 0 {
		return nil, errPhotoNotImage
	}
	return photo, nil
}
