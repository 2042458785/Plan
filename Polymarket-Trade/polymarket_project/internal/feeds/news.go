package feeds

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"Polymarket/internal/polymarket"
)

// NewsItem is a breaking news alert from RSS primary feeds or optional Tree News WS.
type NewsItem struct {
	Source       string
	Title        string
	PublishedAt  time.Time
	MatchedSlugs []string
}

// NewsShield monitors breaking news feeds and activates a temporary anti-adverse-selection shield
// on matched Polymarket events so passive Maker orders are paused/cancelled during sudden news shocks.
type NewsShield struct {
	urls   []string
	http   *http.Client
	shield time.Duration

	mu      sync.RWMutex
	seen    map[string]bool
	items   []NewsItem
	blocked map[string]shieldEntry
}

type shieldEntry struct {
	reason  string
	expires time.Time
}

func NewNewsShield() *NewsShield {
	raw := strings.TrimSpace(os.Getenv("NEWS_RSS_URLS"))
	var urls []string
	if raw != "" {
		for _, u := range strings.Split(raw, ",") {
			if u = strings.TrimSpace(u); u != "" {
				urls = append(urls, u)
			}
		}
	} else {
		// Free public primary-source / crypto-macro RSS feeds (zero API key required).
		urls = []string{
			"https://www.federalreserve.gov/feeds/press_all.xml",
			"https://www.coindesk.com/arc/outboundfeeds/rss/",
		}
	}
	return &NewsShield{
		urls:    urls,
		http:    &http.Client{Timeout: 6 * time.Second},
		shield:  90 * time.Second,
		seen:    make(map[string]bool),
		blocked: make(map[string]shieldEntry),
	}
}

type rssDoc struct {
	Channel struct {
		Title string `xml:"title"`
		Items []struct {
			Title   string `xml:"title"`
			PubDate string `xml:"pubDate"`
		} `xml:"item"`
	} `xml:"channel"`
}

// PollOnce checks all configured feeds, maps fresh (<15m) headlines to watched events, and updates kill-switch shields.
func (n *NewsShield) PollOnce(ctx context.Context, events []polymarket.Event) []NewsItem {
	now := time.Now()
	var fresh []NewsItem

	for _, u := range n.urls {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "polymarket-arb-terminal/2.0")
		resp, err := n.http.Do(req)
		if err != nil {
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		resp.Body.Close()
		if resp.StatusCode != 200 {
			continue
		}
		var doc rssDoc
		if err := xml.Unmarshal(raw, &doc); err != nil {
			continue
		}
		src := doc.Channel.Title
		if src == "" {
			src = "RSS"
		}
		for i, it := range doc.Channel.Items {
			if i >= 12 {
				break
			}
			title := strings.TrimSpace(it.Title)
			if title == "" {
				continue
			}
			pub := parseRSSDate(it.PubDate)
			n.mu.Lock()
			already := n.seen[title]
			n.seen[title] = true
			n.mu.Unlock()
			if already {
				continue
			}
			matched := matchHeadlineToEvents(title, events)
			item := NewsItem{Source: src, Title: title, PublishedAt: pub, MatchedSlugs: matched}
			fresh = append(fresh, item)

			// Trigger adverse-selection shield ONLY for truly breaking headlines (< 15 minutes old).
			if !pub.IsZero() && now.Sub(pub) <= 15*time.Minute && len(matched) > 0 {
				n.mu.Lock()
				for _, slug := range matched {
					n.blocked[slug] = shieldEntry{reason: title, expires: now.Add(n.shield)}
				}
				n.mu.Unlock()
			}
		}
	}

	if len(fresh) > 0 {
		n.mu.Lock()
		n.items = append(fresh, n.items...)
		if len(n.items) > 30 {
			n.items = n.items[:30]
		}
		n.mu.Unlock()
	}
	return fresh
}

// ActiveShields returns currently active eventSlug -> breaking headline shields (pruning expired ones).
func (n *NewsShield) ActiveShields() map[string]string {
	now := time.Now()
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make(map[string]string)
	for slug, entry := range n.blocked {
		if now.Before(entry.expires) {
			out[slug] = entry.reason
		} else {
			delete(n.blocked, slug)
		}
	}
	return out
}

// RecentItems returns recent news headlines for TUI display.
func (n *NewsShield) RecentItems(limit int) []NewsItem {
	n.mu.RLock()
	defer n.mu.RUnlock()
	k := min(limit, len(n.items))
	out := make([]NewsItem, k)
	copy(out, n.items[:k])
	return out
}

func parseRSSDate(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, time.RFC3339, time.RFC822Z} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}

var stopWords = map[string]bool{
	"will": true, "the": true, "for": true, "and": true, "with": true, "from": true,
	"that": true, "this": true, "before": true, "after": true, "what": true, "when": true,
	"where": true, "price": true, "market": true, "2025": true, "2026": true, "2027": true,
}

func matchHeadlineToEvents(headline string, events []polymarket.Event) []string {
	lowH := strings.ToLower(headline)
	var matched []string
	for _, ev := range events {
		words := strings.FieldsFunc(strings.ToLower(ev.Title), func(r rune) bool {
			return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
		})
		hits := 0
		for _, w := range words {
			if len(w) < 4 || stopWords[w] {
				continue
			}
			if strings.Contains(lowH, w) {
				hits++
			}
		}
		if hits >= 2 {
			matched = append(matched, ev.Slug)
		}
	}
	return matched
}
