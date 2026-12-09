package analytics

import "strings"

// Client describes a browser coarsely (no version, nothing identifying).
type Client struct {
	Device  string // mobile, tablet, desktop
	Browser string
	OS      string
	Bot     bool
}

var bots = []string{"bot", "crawl", "spider", "slurp", "lighthouse", "headless", "monitor", "uptime", "curl", "wget", "python", "go-http", "preview", "facebookexternalhit", "scan"}

// ParseUA classifies a user agent string.
func ParseUA(ua string) Client {
	u := strings.ToLower(ua)
	var c Client
	if u == "" {
		c.Bot = true
		return c
	}
	for _, b := range bots {
		if strings.Contains(u, b) {
			c.Bot = true
			break
		}
	}
	switch {
	case strings.Contains(u, "ipad") || strings.Contains(u, "tablet") ||
		(strings.Contains(u, "android") && !strings.Contains(u, "mobile")):
		c.Device = "tablette"
	case strings.Contains(u, "mobi") || strings.Contains(u, "iphone"):
		c.Device = "mobile"
	default:
		c.Device = "ordinateur"
	}
	switch {
	case strings.Contains(u, "edg/") || strings.Contains(u, "edga/") || strings.Contains(u, "edgios/"):
		c.Browser = "Edge"
	case strings.Contains(u, "opr/") || strings.Contains(u, "opera"):
		c.Browser = "Opera"
	case strings.Contains(u, "samsungbrowser"):
		c.Browser = "Samsung Internet"
	case strings.Contains(u, "firefox/") || strings.Contains(u, "fxios/"):
		c.Browser = "Firefox"
	case strings.Contains(u, "chrome/") || strings.Contains(u, "crios/") || strings.Contains(u, "chromium"):
		c.Browser = "Chrome"
	case strings.Contains(u, "safari/"):
		c.Browser = "Safari"
	default:
		c.Browser = "Autre"
	}
	switch {
	case strings.Contains(u, "iphone") || strings.Contains(u, "ipad") || strings.Contains(u, "ipod"):
		c.OS = "iOS"
	case strings.Contains(u, "android"):
		c.OS = "Android"
	case strings.Contains(u, "windows"):
		c.OS = "Windows"
	case strings.Contains(u, "mac os x") || strings.Contains(u, "macintosh"):
		c.OS = "macOS"
	case strings.Contains(u, "cros"):
		c.OS = "ChromeOS"
	case strings.Contains(u, "linux"):
		c.OS = "Linux"
	default:
		c.OS = "Autre"
	}
	return c
}
