package main

import (
	"fmt"
	"golang.org/x/net/html"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
)

type PageData struct {
	URL        string
	Title      string
	Headers    []string
	Paragraphs []string
	Images     []string
}

func getHref(t html.Token) (ok bool, href string) {
	for _, a := range t.Attr {
		if a.Key == "href" {
			href = a.Val
			ok = true
		}
	}
	return
}

func crawl(pageURL string, baseURL *url.URL, chUrls chan string, chData chan PageData, chFinished chan bool) {
	defer func() { chFinished <- true }()

	resp, err := http.Get(pageURL)
	if err != nil {
		fmt.Println("ERROR: failed to crawl:", pageURL)
		return
	}
	defer resp.Body.Close()

	z := html.NewTokenizer(resp.Body)
	var page PageData
	page.URL = pageURL

	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			chData <- page
			return
		case html.StartTagToken:
			t := z.Token()

			// Scrape links
			if t.Data == "a" {
				ok, href := getHref(t)
				if ok {
					// Resolve relative URLs
					u, err := url.Parse(href)
					if err == nil {
						resolved := baseURL.ResolveReference(u)
						// Only crawl same domain
						if resolved.Host == baseURL.Host {
							chUrls <- resolved.String()
						}
					}
				}
			}

			// Scrape title
			if t.Data == "title" {
				z.Next()
				page.Title = strings.TrimSpace(string(z.Text()))
			}

			// Scrape headers <h1>-<h6>
			if strings.HasPrefix(t.Data, "h") && len(t.Data) == 2 && t.Data[1] >= '1' && t.Data[1] <= '6' {
				z.Next()
				page.Headers = append(page.Headers, strings.TrimSpace(string(z.Text())))
			}

			// Scrape paragraphs
			if t.Data == "p" {
				z.Next()
				page.Paragraphs = append(page.Paragraphs, strings.TrimSpace(string(z.Text())))
			}

			// Scrape images
			if t.Data == "img" {
				for _, a := range t.Attr {
					if a.Key == "src" {
						u, err := url.Parse(a.Val)
						if err == nil {
							imgURL := baseURL.ResolveReference(u).String()
							page.Images = append(page.Images, imgURL)
						}
					}
				}
			}
		}
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run main.go <seed_url1> <seed_url2> ...")
		return
	}

	foundUrls := make(map[string]bool)
	var mu sync.Mutex
	chUrls := make(chan string)
	chData := make(chan PageData)
	chFinished := make(chan bool)

	activeCrawls := 0

	for _, seed := range os.Args[1:] {
		baseURL, err := url.Parse(seed)
		if err != nil {
			fmt.Println("Invalid seed URL:", seed)
			continue
		}

		mu.Lock()
		if !foundUrls[seed] {
			foundUrls[seed] = true
			activeCrawls++
			go crawl(seed, baseURL, chUrls, chData, chFinished)
		}
		mu.Unlock()
	}

	for activeCrawls > 0 {
		select {
		case u := <-chUrls:
			parsed, err := url.Parse(u)
			if err != nil {
				continue
			}
			mu.Lock()
			if !foundUrls[u] && parsed.Host == parsed.Host {
				foundUrls[u] = true
				activeCrawls++
				go crawl(u, parsed, chUrls, chData, chFinished)
			}
			mu.Unlock()
		case data := <-chData:
			fmt.Println("\nScraped:", data.URL)
			fmt.Println("Title:", data.Title)
			fmt.Println("Headers:", data.Headers)
			fmt.Println("Paragraphs:", data.Paragraphs)
			fmt.Println("Images:", data.Images)
		case <-chFinished:
			activeCrawls--
		}
	}

	fmt.Println("\nTotal unique URLs found:", len(foundUrls))
}
