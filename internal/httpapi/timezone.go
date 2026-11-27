package httpapi

import (
	"os"
	"strings"
	"time"
)

func timeZoneName(location *time.Location) string {
	if location == nil {
		location = time.Local
	}
	name := location.String()
	if name != "" && name != "Local" {
		return name
	}
	if fromEnv := timeZoneFromEnv(); fromEnv != "" {
		return fromEnv
	}
	if fromFile := timeZoneFromFile("/etc/timezone"); fromFile != "" {
		return fromFile
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if fromLink := timeZoneFromPath(target); fromLink != "" {
			return fromLink
		}
	}
	return name
}

func timeZoneFromEnv() string {
	return timeZoneFromPath(strings.TrimSpace(os.Getenv("TZ")))
}

func timeZoneFromFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(strings.SplitN(string(raw), "\n", 2)[0])
	return timeZoneFromPath(line)
}

func timeZoneFromPath(value string) string {
	value = strings.TrimPrefix(strings.TrimSpace(value), ":")
	if value == "" {
		return ""
	}
	if index := strings.LastIndex(value, "zoneinfo/"); index >= 0 {
		value = value[index+len("zoneinfo/"):]
	}
	if _, err := time.LoadLocation(value); err != nil {
		return ""
	}
	return value
}
