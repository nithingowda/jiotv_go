package handlers

import (
	"encoding/base64"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/jiotv-go/jiotv_go/v3/pkg/store"
	"github.com/stretchr/testify/require"
)

func TestIPTVSettingsAndXtreamAccounts(t *testing.T) {
	cleanup, err := store.SetupTestPathPrefix()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	previous, previousPath := iptvState.settings, iptvState.path
	t.Cleanup(func() { iptvState.settings, iptvState.path = previous, previousPath })
	require.NoError(t, InitializeIPTVSettings())

	app := fiber.New(fiber.Config{StreamRequestBody: true})
	app.Post("/settings", SettingsAdmin, UpdateIPTVSettings)
	app.Get("/player_api.php", XtreamAPI)
	app.Get("/playlist.m3u", PlaylistHandler)
	app.Get("/channels", ChannelsHandler)
	app.Get("/live/:username/:password/:stream", XtreamPlaybackAuth, func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusNoContent)
	})
	password := iptvState.settings.AdminPassword
	status := func(method, path string, form url.Values, admin bool) int {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if admin {
			req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("admin:"+password)))
		}
		resp, err := app.Test(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		return resp.StatusCode
	}
	form := url.Values{"action": {"save"}, "drm": {"on"}, "xtream": {"on"}, "catchup": {"on"}}
	require.Equal(t, 401, status("POST", "/settings", form, false))
	require.Equal(t, 403, status("POST", "/settings", form, true))
	form.Set("csrf", settingsCSRF(password))
	require.Equal(t, 303, status("POST", "/settings", form, true))
	require.Equal(t, 404, status("GET", "/playlist.m3u", nil, false))
	require.Equal(t, 404, status("GET", "/channels?type=m3u", nil, false))

	account := url.Values{"action": {"account"}, "csrf": {settingsCSRF(password)}, "username": {"viewer"}, "password": {"example-test-password"}}
	require.Equal(t, 303, status("POST", "/settings", account, true))
	require.NoError(t, InitializeIPTVSettings())
	require.True(t, drmEnabled())
	require.True(t, xtreamCatchupEnabled())
	require.False(t, m3uEnabled())

	login := "/player_api.php?username=viewer&password=example-test-password"
	require.Equal(t, 200, status("GET", login, nil, false))
	require.Equal(t, 204, status("GET", "/live/viewer/example-test-password/146.m3u8", nil, false))
	require.Equal(t, 401, status("GET", "/live/viewer/wrong-password/146.m3u8", nil, false))

	account.Set("password", "updated-test-password")
	require.Equal(t, 303, status("POST", "/settings", account, true))
	require.Equal(t, 401, status("GET", login, nil, false))
	newLogin := strings.Replace(login, "example", "updated", 1)
	require.Equal(t, 200, status("GET", newLogin, nil, false))
	account.Set("action", "delete")
	require.Equal(t, 303, status("POST", "/settings", account, true))
	require.Equal(t, 401, status("GET", newLogin, nil, false))
}
