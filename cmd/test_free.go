package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func main() {
	query := `site:linkedin.com/in/ "VP of Sales" "Motadata"`
	u := "https://search.yahoo.com/search?p=" + url.QueryEscape(query)

	req, err := http.NewRequestWithContext(context.Background(), "GET", u, nil)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Printf("HTTP Error: %v\n", err)
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	bodyStr := string(body)

	lines := strings.Split(bodyStr, "\n")
	fmt.Printf("Total lines: %d\n", len(lines))
	
	count := 0
	for _, line := range lines {
		if strings.Contains(line, "linkedin.com") {
			count++
			if count < 10 {
				fmt.Printf("Line %d (len %d): %s\n", count, len(line), strings.TrimSpace(line))
			}
		}
	}
}
