package handlers

import (
	"compress/gzip"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jiotv-go/jiotv_go/v3/pkg/television"
	"github.com/jiotv-go/jiotv_go/v3/pkg/utils"
)

const xtreamTimezone = "Asia/Kolkata"

var xtreamLocation = time.FixedZone(xtreamTimezone, 19800)

func XtreamAPI(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	username, password := c.Query("username"), c.Query("password")
	if !authenticateXtream(username, password) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"user_info": fiber.Map{"auth": 0}})
	}
	switch c.Query("action") {
	case "":
		now := time.Now().In(xtreamLocation)
		address, err := url.Parse(c.BaseURL())
		if err != nil {
			return err
		}
		port := address.Port()
		if port == "" {
			port = "80"
			if address.Scheme == "https" {
				port = "443"
			}
		}
		return c.JSON(fiber.Map{
			"user_info": fiber.Map{
				"username": username, "password": password, "auth": 1, "status": "Active",
				"exp_date": nil, "is_trial": "0", "allowed_output_formats": []string{"m3u8"},
			},
			"server_info": fiber.Map{
				"url": address.Hostname(), "server_protocol": address.Scheme,
				"port": port, "https_port": port,
				"timezone": xtreamTimezone, "timestamp_now": now.Unix(),
				"time_now": now.Format("2006-01-02 15:04:05"),
			},
		})
	case "get_live_categories", "get_live_streams":
		return xtreamChannels(c)
	case "get_short_epg", "get_simple_data_table":
		return xtreamGuideListings(c)
	default:
		return c.JSON([]fiber.Map{})
	}
}

func xtreamChannels(c *fiber.Ctx) error {
	response, err := television.Channels()
	if err != nil {
		return ErrorMessageHandler(c, err)
	}
	categories := c.Query("action") == "get_live_categories"
	filter := c.Query("category_id")
	seen := make(map[int]bool)
	items := make([]fiber.Map, 0)
	host := c.BaseURL()
	catchup := xtreamCatchupEnabled()
	for _, channel := range response.Result {
		id, err := strconv.Atoi(channel.ID)
		if err != nil || id <= 0 {
			continue
		}
		category := strconv.Itoa(channel.Category)
		if categories {
			if !seen[channel.Category] {
				seen[channel.Category] = true
				items = append(items, fiber.Map{
					"category_id": category, "category_name": television.CategoryMap[channel.Category], "parent_id": 0,
				})
			}
			continue
		}
		if filter != "" && filter != "0" && filter != category {
			continue
		}
		logo := channel.LogoURL
		if logo != "" && !isAbsoluteHTTPURL(logo) {
			logo = host + "/jtvimage/" + logo
		}
		archive, days := 0, 0
		if catchup && channel.IsCatchupAvailable {
			archive, days = 1, 7
		}
		items = append(items, fiber.Map{
			"num": len(items) + 1, "name": channel.Name, "stream_type": "live",
			"stream_id": id, "stream_icon": logo, "epg_channel_id": channel.ID,
			"category_id": category, "tv_archive": archive, "tv_archive_duration": days,
			"direct_source": "",
		})
	}
	return c.JSON(items)
}

func XtreamXMLTV(c *fiber.Ctx) error {
	if !authenticateXtream(c.Query("username"), c.Query("password")) {
		return fiber.ErrUnauthorized
	}
	c.Set("Cache-Control", "no-store")
	file, err := os.Open(filepath.Join(utils.GetPathPrefix(), "epg.xml.gz"))
	if os.IsNotExist(err) {
		return fiber.ErrNotFound
	}
	if err != nil {
		return err
	}
	reader, err := gzip.NewReader(file)
	if err != nil {
		file.Close()
		return err
	}
	c.Type("xml")
	return c.SendStream(&xtreamGuide{Reader: reader, file: file})
}

type xtreamGuide struct {
	*gzip.Reader
	file *os.File
}

func (guide *xtreamGuide) Close() error {
	guide.Reader.Close()
	return guide.file.Close()
}

func XtreamPlaybackAuth(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	if !authenticateXtream(c.Params("username"), c.Params("password")) {
		return fiber.ErrUnauthorized
	}
	return c.Next()
}

func xtreamChannelID(value string) (string, bool) {
	id := strings.TrimSuffix(value, ".m3u8")
	number, err := strconv.Atoi(id)
	return id, err == nil && number > 0 && strconv.Itoa(number) == id
}

func XtreamLive(c *fiber.Ctx) error {
	id, ok := xtreamChannelID(c.Params("stream"))
	if !ok {
		return fiber.ErrNotFound
	}
	return serveLiveHLS(c, id)
}

func XtreamCatchup(c *fiber.Ctx) error {
	if !xtreamCatchupEnabled() {
		return fiber.ErrNotFound
	}
	id, ok := xtreamChannelID(c.Params("stream"))
	if !ok {
		return fiber.ErrNotFound
	}
	minutes, err := strconv.Atoi(c.Params("duration"))
	if err != nil || minutes < 1 || minutes > 7*24*60 {
		return fiber.ErrBadRequest
	}
	start := c.Params("start")
	if _, err := strconv.ParseInt(start, 10, 64); err != nil {
		parsed, err := time.ParseInLocation("2006-01-02:15-04", start, xtreamLocation)
		if err != nil {
			return fiber.ErrBadRequest
		}
		start = strconv.FormatInt(parsed.Unix(), 10)
	}
	return serveIPTVCatchup(c, id+".m3u8", start, minutes)
}

func xtreamGuideListings(c *fiber.Ctx) error {
	id, ok := xtreamChannelID(c.Query("stream_id"))
	if !ok {
		return fiber.ErrBadRequest
	}
	now := time.Now().Unix()
	limit := 4
	short := c.Query("action") == "get_short_epg"
	if requested, err := strconv.Atoi(c.Query("limit")); err == nil && requested > 0 {
		limit = min(requested, 100)
	}
	programmes, err := getCatchupEPG(id, 0)
	if err != nil {
		return fiber.NewError(fiber.StatusBadGateway, "Could not load channel guide")
	}
	listings := make([]fiber.Map, 0, len(programmes))
	for _, programme := range programmes {
		start, _ := programme["startEpoch"].(int64)
		stop, _ := programme["endEpoch"].(int64)
		if start >= epochThreshold {
			start /= 1000
		}
		if stop >= epochThreshold {
			stop /= 1000
		}
		if start <= 0 || stop <= start || (short && stop <= now) {
			continue
		}
		title, _ := programme["showname"].(string)
		description, _ := programme["description"].(string)
		listings = append(listings, fiber.Map{
			"id": fmt.Sprintf("%s-%d", id, start), "channel_id": id,
			"title":           base64.StdEncoding.EncodeToString([]byte(title)),
			"description":     base64.StdEncoding.EncodeToString([]byte(description)),
			"start":           time.Unix(start, 0).In(xtreamLocation).Format("2006-01-02 15:04:05"),
			"end":             time.Unix(stop, 0).In(xtreamLocation).Format("2006-01-02 15:04:05"),
			"start_timestamp": strconv.FormatInt(start, 10), "stop_timestamp": strconv.FormatInt(stop, 10),
		})
		if short && len(listings) >= limit {
			break
		}
	}
	return c.JSON(fiber.Map{"epg_listings": listings})
}
