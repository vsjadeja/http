package http

import (
	"net/http"
	"strings"
)

var (
	browsers = []string{"Opera", "Opera Mini", "Opera Touch", "Chrome",
		"Firefox", "Internet Explorer", "Safari", "Edge", "Vivaldi",
	}

	bots = []string{
		"Googlebot", "Twitterbot", "facebookexternalhit", "Applebot", "Slackbot",
	}
)

func getPlatform(r *http.Request) string {
	platform := r.UserAgent()
	if strings.Contains(strings.ToLower(platform), "php") {
		return "PHP"
	}
	if strings.Contains(strings.ToLower(platform), "ios") {
		return "iOS"
	}
	if strings.Contains(strings.ToLower(platform), "okhttp") {
		return "Android"
	}
	if strings.Contains(strings.ToLower(platform), "python") {
		return "Python"
	}
	if isBrowser(platform) {
		return "Browser"
	}
	if isBot(platform) {
		return "Bot"
	}
	return "Other"
}

func isBrowser(platform string) bool {

	for _, v := range browsers {
		if strings.Contains(platform, v) {
			return true
		}
	}
	return false
}

func isBot(platform string) bool {

	for _, v := range bots {
		if strings.Contains(platform, v) {
			return true
		}
	}
	return false
}
