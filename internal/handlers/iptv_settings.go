package handlers

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/jiotv-go/jiotv_go/v3/pkg/utils"
)

type iptvAccount struct {
	Username string
	Salt     []byte
	Hash     []byte
}

type iptvSettings struct {
	AdminPassword string
	DRM           bool
	M3U           bool
	Xtream        bool
	Catchup       bool
	Accounts      []iptvAccount
}

var iptvState struct {
	sync.RWMutex
	settings *iptvSettings
	path     string
}

func InitializeIPTVSettings() error {
	iptvState.Lock()
	defer iptvState.Unlock()

	path := filepath.Join(utils.GetPathPrefix(), "iptv-settings.json")
	state := iptvSettings{DRM: EnableDRM, M3U: true, Catchup: true}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		state.AdminPassword = rand.Text()
		if err := writeIPTVSettings(path, state); err != nil {
			return fmt.Errorf("create IPTV settings: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("read IPTV settings: %w", err)
	} else if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("decode IPTV settings: %w", err)
	}
	if state.AdminPassword == "" {
		return errors.New("IPTV settings are missing the administrator password")
	}
	iptvState.path = path
	iptvState.settings = &state
	return nil
}

func writeIPTVSettings(path string, state iptvSettings) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".iptv-settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(state)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

func drmEnabled() bool {
	iptvState.RLock()
	defer iptvState.RUnlock()
	if iptvState.settings != nil {
		return iptvState.settings.DRM
	}
	return EnableDRM
}

func m3uEnabled() bool {
	iptvState.RLock()
	defer iptvState.RUnlock()
	return iptvState.settings == nil || iptvState.settings.M3U
}

func secretMatches(expected, supplied string) bool {
	left, right := sha256.Sum256([]byte(expected)), sha256.Sum256([]byte(supplied))
	return subtle.ConstantTimeCompare(left[:], right[:]) == 1
}

func SettingsAdmin(c *fiber.Ctx) error {
	iptvState.RLock()
	password := iptvState.settings.AdminPassword
	iptvState.RUnlock()

	c.Set("Cache-Control", "no-store")
	encoded, ok := settingsBasicPassword(c.Get("Authorization"))
	if ok && secretMatches(password, encoded) {
		return c.Next()
	}
	c.Set("WWW-Authenticate", `Basic realm="JioTV Go Settings", charset="UTF-8"`)
	return c.Status(fiber.StatusUnauthorized).SendString("Sign in as admin to manage IPTV settings.")
}

func settingsBasicPassword(header string) (string, bool) {
	const prefix = "Basic "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(header[len(prefix):])
	if err != nil {
		return "", false
	}
	username, password, ok := strings.Cut(string(decoded), ":")
	return password, ok && username == "admin"
}

func settingsCSRF(password string) string {
	sum := sha256.Sum256([]byte("iptv-settings:" + password))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func IPTVSettingsPage(c *fiber.Ctx) error {
	iptvState.RLock()
	defer iptvState.RUnlock()

	state := iptvState.settings
	usernames := make([]string, 0, len(state.Accounts))
	for _, account := range state.Accounts {
		usernames = append(usernames, account.Username)
	}
	return c.Render("views/iptv_settings", fiber.Map{
		"DRM": state.DRM, "M3U": state.M3U, "Xtream": state.Xtream,
		"Usernames": usernames, "CSRF": settingsCSRF(state.AdminPassword),
		"Catchup": state.Catchup, "Server": c.BaseURL(),
		"Saved": c.Query("saved") == "1",
	})
}

var iptvUsername = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,47}$`)
var iptvPassword = regexp.MustCompile(`^[A-Za-z0-9_.~-]{12,72}$`)

func UpdateIPTVSettings(c *fiber.Ctx) error {
	iptvState.Lock()
	defer iptvState.Unlock()

	next := *iptvState.settings
	if !secretMatches(settingsCSRF(next.AdminPassword), c.FormValue("csrf")) {
		return fiber.ErrForbidden
	}
	next.Accounts = slices.Clone(next.Accounts)
	switch c.FormValue("action") {
	case "save":
		next.DRM = c.FormValue("drm") == "on"
		next.M3U = c.FormValue("m3u") == "on"
		next.Xtream = c.FormValue("xtream") == "on"
		next.Catchup = c.FormValue("catchup") == "on"
	case "account":
		username, password := c.FormValue("username"), c.FormValue("password")
		if !iptvUsername.MatchString(username) || !iptvPassword.MatchString(password) {
			return fiber.NewError(400, "Use a valid username and a 12 to 72 character IPTV password.")
		}
		salt := make([]byte, 16)
		rand.Read(salt)
		hash, err := pbkdf2.Key(sha256.New, password, salt, 100000, 32)
		if err != nil {
			return err
		}
		account := iptvAccount{Username: username, Salt: salt, Hash: hash}
		index := slices.IndexFunc(next.Accounts, func(a iptvAccount) bool { return a.Username == username })
		if index < 0 {
			next.Accounts = append(next.Accounts, account)
		} else {
			next.Accounts[index] = account
		}
	case "delete":
		username := c.FormValue("username")
		next.Accounts = slices.DeleteFunc(next.Accounts, func(a iptvAccount) bool { return a.Username == username })
	default:
		return fiber.ErrBadRequest
	}
	if err := writeIPTVSettings(iptvState.path, next); err != nil {
		return fmt.Errorf("save IPTV settings: %w", err)
	}
	iptvState.settings = &next
	return c.Redirect("/settings?saved=1", fiber.StatusSeeOther)
}

func authenticateXtream(username, password string) bool {
	if !iptvUsername.MatchString(username) || !iptvPassword.MatchString(password) {
		return false
	}
	iptvState.RLock()
	state := iptvState.settings
	iptvState.RUnlock()
	if state == nil || !state.Xtream {
		return false
	}
	for _, account := range state.Accounts {
		if account.Username == username {
			hash, err := pbkdf2.Key(sha256.New, password, account.Salt, 100000, 32)
			return err == nil && subtle.ConstantTimeCompare(account.Hash, hash) == 1
		}
	}
	return false
}

func xtreamCatchupEnabled() bool {
	iptvState.RLock()
	defer iptvState.RUnlock()
	return iptvState.settings != nil && iptvState.settings.Catchup
}
