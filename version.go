package main

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const currentVersion = "0.3"
const latestURL = "https://reet-cli.pages.dev/latest"

var numericVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,2}$`)

func versionParts(s string) ([3]uint64, bool) {
	var parts [3]uint64
	if !numericVersion.MatchString(s) {
		return parts, false
	}
	for i, part := range strings.Split(s, ".") {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return parts, false
		}
		parts[i] = n
	}
	return parts, true
}

func checkUpdate(endpoint string, output io.Writer) {
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(endpoint)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 65))
	if err != nil || len(body) > 64 {
		return
	}
	latest := strings.TrimPrefix(strings.TrimSpace(string(body)), "v")
	remote, valid := versionParts(latest)
	if !valid {
		return
	}
	local, _ := versionParts(currentVersion)
	for i := range local {
		if remote[i] != local[i] {
			if remote[i] > local[i] {
				fmt.Fprintf(output, "reet %s 已发布（当前 %s），请更新 reet。\n", latest, currentVersion)
			}
			return
		}
	}
}
