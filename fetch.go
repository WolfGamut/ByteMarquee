package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	neturl "net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type parsedFeed struct {
	FeedTitle    string
	DetectedType string
	Articles     []Article
}

type rssFeed struct {
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title string    `xml:"title"`
	Items []rssItem `xml:"item"`
}

type rssItem struct {
	Title          string            `xml:"title"`
	Link           string            `xml:"link"`
	Description    string            `xml:"description"`
	ContentEncoded string            `xml:"encoded"`
	GUID           string            `xml:"guid"`
	PubDate        string            `xml:"pubDate"`
	Categories     []string          `xml:"category"`
	Enclosure      rssEnclosure      `xml:"enclosure"`
	MediaContents  []rssMediaContent `xml:"content"`
	MediaThumbs    []rssMediaThumb   `xml:"thumbnail"`
}

type rssEnclosure struct {
	URL  string `xml:"url,attr"`
	Type string `xml:"type,attr"`
}

type rssMediaContent struct {
	URL        string          `xml:"url,attr"`
	Type       string          `xml:"type,attr"`
	Medium     string          `xml:"medium,attr"`
	Thumbnails []rssMediaThumb `xml:"thumbnail"`
}

type rssMediaThumb struct {
	URL string `xml:"url,attr"`
}

type atomFeed struct {
	Title   string      `xml:"title"`
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID         string         `xml:"id"`
	Title      string         `xml:"title"`
	Summary    string         `xml:"summary"`
	Content    string         `xml:"content"`
	Published  string         `xml:"published"`
	Updated    string         `xml:"updated"`
	Links      []atomLink     `xml:"link"`
	Categories []atomCategory `xml:"category"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

type atomCategory struct {
	Term string `xml:"term,attr"`
}

type fetchOutcome struct {
	status   SourceStatus
	articles []Article
	inspect  SourceInspection
	err      error
}

var (
	htmlTagRE = regexp.MustCompile(`(?is)<[^>]+>`)
	scriptRE  = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	styleRE   = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	imgRE     = regexp.MustCompile(`(?is)<img[^>]+(?:src|data-src)=["']([^"']+)["']`)
	moreRE    = regexp.MustCompile(`(?is)\bmore\.\.\.$`)
	ogImageRE = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["']og:image["'][^>]+content=["']([^"']+)["']`),
		regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']+)["'][^>]+(?:property|name)=["']og:image["']`),
		regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["']twitter:image["'][^>]+content=["']([^"']+)["']`),
		regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']+)["'][^>]+(?:property|name)=["']twitter:image["']`),
	}
)

func (a *App) fetchArticles() ([]Article, map[string]SourceStatus, map[string]SourceInspection, error) {
	statuses := make(map[string]SourceStatus, len(a.cfg.Sources))
	inspections := make(map[string]SourceInspection, len(a.cfg.Sources))
	var enabledSources []SourceConfig
	for _, src := range a.cfg.Sources {
		statuses[src.ID] = SourceStatus{
			ID:      src.ID,
			Name:    src.Name,
			URL:     src.URL,
			Type:    src.Type,
			Enabled: src.Enabled,
			Notes:   src.Notes,
		}
		if !src.Enabled {
			status := statuses[src.ID]
			status.Error = "disabled in settings"
			statuses[src.ID] = status
			inspections[src.ID] = SourceInspection{
				SourceID:   src.ID,
				SourceName: src.Name,
			}
			continue
		}
		enabledSources = append(enabledSources, src)
	}

	if len(enabledSources) == 0 {
		return nil, statuses, inspections, fmt.Errorf("no sources are enabled")
	}

	outcomes := make(chan fetchOutcome, len(enabledSources))
	var wg sync.WaitGroup
	for _, src := range enabledSources {
		src := src
		wg.Add(1)
		go func() {
			defer wg.Done()
			articles, status, inspect, err := a.fetchSource(src)
			outcomes <- fetchOutcome{status: status, articles: articles, inspect: inspect, err: err}
		}()
	}

	wg.Wait()
	close(outcomes)

	var combined []Article
	var successCount int
	for outcome := range outcomes {
		statuses[outcome.status.ID] = outcome.status
		inspections[outcome.status.ID] = outcome.inspect
		if outcome.err != nil {
			continue
		}
		successCount++
		combined = append(combined, outcome.articles...)
	}

	selected := a.selectFreshArticles(combined)
	a.fillMissingImages(selected)

	if successCount == 0 {
		return nil, statuses, inspections, fmt.Errorf("all enabled sources failed")
	}

	sort.Slice(selected, func(i, j int) bool {
		return selected[i].PublishedAt.After(selected[j].PublishedAt)
	})

	return selected, statuses, inspections, nil
}

func (a *App) fetchSource(source SourceConfig) ([]Article, SourceStatus, SourceInspection, error) {
	articles, status, inspect, _, err := a.fetchSourcePreview(source)
	return articles, status, inspect, err
}

func (a *App) fetchSourcePreview(source SourceConfig) ([]Article, SourceStatus, SourceInspection, parsedFeed, error) {
	status := SourceStatus{
		ID:          source.ID,
		Name:        source.Name,
		URL:         source.URL,
		Type:        source.Type,
		Enabled:     source.Enabled,
		Notes:       source.Notes,
		LastAttempt: nowUTC(),
	}

	req, err := http.NewRequest(http.MethodGet, source.URL, nil)
	if err != nil {
		status.Error = err.Error()
		return nil, status, emptySourceInspection(source), parsedFeed{}, err
	}
	req.Header.Set("User-Agent", a.cfg.UserAgent)
	req.Header.Set("Accept", "application/rss+xml, application/xml, text/xml, */*;q=0.8")

	resp, err := a.feedClient.Do(req)
	if err != nil {
		status.Error = err.Error()
		a.logger.Printf("[%s] fetch failed: %v", source.Name, err)
		return nil, status, emptySourceInspection(source), parsedFeed{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("unexpected HTTP %d", resp.StatusCode)
		status.Error = err.Error()
		a.logger.Printf("[%s] fetch failed: %v", source.Name, err)
		return nil, status, emptySourceInspection(source), parsedFeed{}, err
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 6<<20))
	if err != nil {
		status.Error = err.Error()
		return nil, status, emptySourceInspection(source), parsedFeed{}, err
	}

	parsed, err := parseFeed(body, source)
	if err != nil {
		status.Error = err.Error()
		a.logger.Printf("[%s] parse failed: %v", source.Name, err)
		return nil, status, emptySourceInspection(source), parsedFeed{}, err
	}

	if status.Type == "auto" || status.Type == "" {
		status.Type = parsed.DetectedType
	}
	if len(parsed.Articles) > a.cfg.MaxFeedItemsPerSource {
		parsed.Articles = parsed.Articles[:a.cfg.MaxFeedItemsPerSource]
	}
	accepted, inspect := a.evaluateSourceArticles(source, parsed.Articles)

	status.FetchedCount = len(parsed.Articles)
	status.AcceptedCount = len(accepted)
	status.LastSuccess = inspect.UpdatedAt

	return accepted, status, inspect, parsed, nil
}

func (a *App) evaluateSourceArticles(source SourceConfig, parsedArticles []Article) ([]Article, SourceInspection) {
	inspect := SourceInspection{
		SourceID:   source.ID,
		SourceName: source.Name,
		UpdatedAt:  nowUTC(),
	}

	accepted := make([]Article, 0, len(parsedArticles))
	inspect.Accepted = make([]SourceStory, 0, len(parsedArticles))
	inspect.Blocked = make([]SourceStory, 0, len(parsedArticles))

	for _, article := range parsedArticles {
		allowed, reason := a.allowArticleWithReason(article, source)
		if allowed {
			accepted = append(accepted, article)
			inspect.Accepted = append(inspect.Accepted, sourceStoryFromArticle(article, ""))
			continue
		}

		inspect.Blocked = append(inspect.Blocked, sourceStoryFromArticle(article, reason))
	}

	inspect.FetchedCount = len(parsedArticles)
	inspect.AcceptedCount = len(inspect.Accepted)
	inspect.BlockedCount = len(inspect.Blocked)

	return accepted, inspect
}

func emptySourceInspection(source SourceConfig) SourceInspection {
	return SourceInspection{
		SourceID:   source.ID,
		SourceName: source.Name,
	}
}

func sourceStoryFromArticle(article Article, reason string) SourceStory {
	return SourceStory{
		ID:          article.ID,
		Title:       article.Title,
		Summary:     article.Summary,
		URL:         article.URL,
		PublishedAt: article.PublishedAt,
		Tags:        append([]string(nil), article.Tags...),
		Reason:      reason,
	}
}

func parseFeed(body []byte, source SourceConfig) (parsedFeed, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))
	root := detectRootElement(trimmed)

	switch root {
	case "rss":
		return parseRSS(trimmed, source)
	case "feed":
		return parseAtom(trimmed, source)
	default:
		if strings.EqualFold(source.Type, "atom") {
			return parseAtom(trimmed, source)
		}
		return parseRSS(trimmed, source)
	}
}

func detectRootElement(body []byte) string {
	decoder := xml.NewDecoder(bytes.NewReader(body))
	for {
		token, err := decoder.Token()
		if err != nil {
			return ""
		}
		if start, ok := token.(xml.StartElement); ok {
			return start.Name.Local
		}
	}
}

func parseRSS(body []byte, source SourceConfig) (parsedFeed, error) {
	var feed rssFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return parsedFeed{}, err
	}

	var articles []Article
	for _, item := range feed.Channel.Items {
		publishedAt, err := parsePublishedTime(item.PubDate)
		if err != nil {
			continue
		}

		link := normalizeURL(item.Link, source.ParserHints)
		title := cleanInlineText(item.Title)
		summary := chooseSummary(item.Description, item.ContentEncoded, source.ParserHints)
		image := chooseRSSImage(item, link)
		tags := compactStrings(item.Categories)
		guid := item.GUID
		if guid == "" {
			guid = link
		}

		articles = append(articles, Article{
			ID:          articleID(source.ID, guid, title, link),
			SourceID:    source.ID,
			Source:      source.Name,
			Title:       title,
			Summary:     summary,
			Image:       image,
			URL:         link,
			PublishedAt: publishedAt.UTC(),
			Tags:        tags,
		})
	}

	return parsedFeed{
		FeedTitle:    cleanInlineText(feed.Channel.Title),
		DetectedType: "rss",
		Articles:     articles,
	}, nil
}

func parseAtom(body []byte, source SourceConfig) (parsedFeed, error) {
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return parsedFeed{}, err
	}

	var articles []Article
	for _, entry := range feed.Entries {
		publishedAt, err := parsePublishedTime(firstNonEmpty(entry.Published, entry.Updated))
		if err != nil {
			continue
		}

		link := normalizeURL(atomEntryLink(entry.Links), source.ParserHints)
		title := cleanInlineText(entry.Title)
		summary := chooseSummary(entry.Summary, entry.Content, source.ParserHints)
		image := firstNonEmpty(extractFirstImageURL(entry.Content), extractFirstImageURL(entry.Summary))

		var tags []string
		for _, category := range entry.Categories {
			tags = append(tags, category.Term)
		}

		articles = append(articles, Article{
			ID:          articleID(source.ID, entry.ID, title, link),
			SourceID:    source.ID,
			Source:      source.Name,
			Title:       title,
			Summary:     summary,
			Image:       image,
			URL:         link,
			PublishedAt: publishedAt.UTC(),
			Tags:        compactStrings(tags),
		})
	}

	return parsedFeed{
		FeedTitle:    cleanInlineText(feed.Title),
		DetectedType: "atom",
		Articles:     articles,
	}, nil
}

func atomEntryLink(links []atomLink) string {
	for _, link := range links {
		if link.Rel == "" || link.Rel == "alternate" {
			return link.Href
		}
	}
	if len(links) > 0 {
		return links[0].Href
	}
	return ""
}

func chooseRSSImage(item rssItem, pageURL string) string {
	for _, media := range item.MediaContents {
		if looksLikeImage(media.URL) || strings.EqualFold(media.Medium, "image") || strings.HasPrefix(strings.ToLower(media.Type), "image/") {
			return media.URL
		}
		for _, thumb := range media.Thumbnails {
			if looksLikeImage(thumb.URL) {
				return thumb.URL
			}
		}
	}
	for _, thumb := range item.MediaThumbs {
		if looksLikeImage(thumb.URL) {
			return thumb.URL
		}
	}
	if looksLikeImage(item.Enclosure.URL) || strings.HasPrefix(strings.ToLower(item.Enclosure.Type), "image/") {
		return item.Enclosure.URL
	}
	if image := extractFirstImageURL(item.Description); image != "" {
		return resolveURL(pageURL, image)
	}
	if image := extractFirstImageURL(item.ContentEncoded); image != "" {
		return resolveURL(pageURL, image)
	}
	return ""
}

func chooseSummary(description, content string, hints ParserHints) string {
	primary := description
	secondary := content
	if hints.PreferContentEncoded && content != "" {
		primary, secondary = content, description
	}
	if hints.PreferDescription && description != "" {
		primary, secondary = description, content
	}

	if summary := cleanSummary(primary); summary != "" {
		return summary
	}
	return cleanSummary(secondary)
}

func cleanSummary(raw string) string {
	if raw == "" {
		return ""
	}

	plain := raw
	plain = scriptRE.ReplaceAllString(plain, " ")
	plain = styleRE.ReplaceAllString(plain, " ")
	plain = htmlTagRE.ReplaceAllString(plain, " ")
	plain = html.UnescapeString(plain)
	plain = strings.ReplaceAll(plain, "\u00a0", " ")
	plain = strings.ReplaceAll(plain, "This article originally appeared on Engadget at", " ")
	plain = strings.ReplaceAll(plain, "Read full article", " ")
	plain = strings.ReplaceAll(plain, "Comments", " ")
	plain = strings.TrimSpace(collapseWhitespace(plain))
	plain = moreRE.ReplaceAllString(plain, "")
	return trimRunes(plain, 360)
}

func cleanInlineText(raw string) string {
	text := html.UnescapeString(raw)
	text = htmlTagRE.ReplaceAllString(text, " ")
	return strings.TrimSpace(collapseWhitespace(text))
}

func extractFirstImageURL(raw string) string {
	match := imgRE.FindStringSubmatch(raw)
	if len(match) < 2 {
		return ""
	}
	return html.UnescapeString(strings.TrimSpace(match[1]))
}

func parsePublishedTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("missing published time")
	}

	layouts := []string{
		time.RFC1123Z,
		time.RFC1123,
		time.RFC3339,
		time.RFC3339Nano,
		"Mon, 02 Jan 2006 15:04:05 MST",
	}

	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, fmt.Errorf("unsupported published time %q", raw)
}

func normalizeURL(raw string, hints ParserHints) string {
	raw = strings.TrimSpace(html.UnescapeString(raw))
	if raw == "" {
		return ""
	}

	parsed, err := neturl.Parse(raw)
	if err != nil {
		return raw
	}

	query := parsed.Query()
	commonKeys := []string{"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content", "src", "guccounter", "guce_referrer", "guce_referrer_sig"}
	for _, key := range commonKeys {
		query.Del(key)
	}
	for _, key := range hints.StripQueryKeys {
		query.Del(key)
	}

	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func resolveURL(pageURL, ref string) string {
	if ref == "" {
		return ""
	}
	base, err := neturl.Parse(pageURL)
	if err != nil {
		return ref
	}
	target, err := neturl.Parse(ref)
	if err != nil {
		return ref
	}
	return base.ResolveReference(target).String()
}

func looksLikeImage(raw string) bool {
	value := strings.ToLower(raw)
	return strings.Contains(value, ".jpg") || strings.Contains(value, ".jpeg") || strings.Contains(value, ".png") || strings.Contains(value, ".webp") || strings.Contains(value, ".gif")
}

func articleID(parts ...string) string {
	sum := sha1.Sum([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

func (a *App) selectFreshArticles(all []Article) []Article {
	sort.Slice(all, func(i, j int) bool {
		return all[i].PublishedAt.After(all[j].PublishedAt)
	})

	limit := a.cfg.ArticlePoolSize

	selected := make([]Article, 0, limit)
	for _, article := range all {
		selected = append(selected, article)
		if len(selected) == limit {
			return selected
		}
	}

	return selected
}

func (a *App) fillMissingImages(articles []Article) {
	type imageResult struct {
		index int
		image string
	}

	var missing []int
	for i := range articles {
		if strings.TrimSpace(articles[i].Image) == "" {
			missing = append(missing, i)
		}
		if len(missing) >= a.cfg.MaxImageScrapeArticles {
			break
		}
	}

	if len(missing) == 0 {
		return
	}

	results := make(chan imageResult, len(missing))
	var wg sync.WaitGroup
	for _, idx := range missing {
		idx := idx
		wg.Add(1)
		go func() {
			defer wg.Done()
			image := a.scrapeOpenGraphImage(articles[idx].URL)
			if image != "" {
				results <- imageResult{index: idx, image: image}
			}
		}()
	}

	wg.Wait()
	close(results)

	for result := range results {
		articles[result.index].Image = result.image
	}
}

func (a *App) scrapeOpenGraphImage(pageURL string) string {
	req, err := http.NewRequest(http.MethodGet, pageURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", a.cfg.UserAgent)

	resp, err := a.imageClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ""
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ""
	}
	page := string(body)
	for _, re := range ogImageRE {
		match := re.FindStringSubmatch(page)
		if len(match) >= 2 {
			return resolveURL(pageURL, html.UnescapeString(strings.TrimSpace(match[1])))
		}
	}

	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
