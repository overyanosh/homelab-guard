package imageupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const manifestAccept = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

var (
	tagPattern   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	repoPattern  = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)*$`)
	versionTagRE = regexp.MustCompile(`^v?(\d+(?:\.\d+)*)(.*)$`)
	bearerPartRE = regexp.MustCompile(`([A-Za-z]+)="([^"]*)"`)
)

var supportedRegistries = map[string]string{
	"docker.io":            "registry-1.docker.io",
	"index.docker.io":      "registry-1.docker.io",
	"registry-1.docker.io": "registry-1.docker.io",
	"ghcr.io":              "ghcr.io",
	"quay.io":              "quay.io",
	"gcr.io":               "gcr.io",
	"mcr.microsoft.com":    "mcr.microsoft.com",
	"registry.gitlab.com":  "registry.gitlab.com",
	"lscr.io":              "lscr.io",
	"registry.k8s.io":      "registry.k8s.io",
}

type Reference struct {
	Registry   string
	Repository string
	Tag        string
}

type Result struct {
	HasUpdate     bool      `json:"has_update"`
	CurrentTag    string    `json:"current_tag,omitempty"`
	LatestTag     string    `json:"latest_tag,omitempty"`
	CurrentDigest string    `json:"current_digest,omitempty"`
	RemoteDigest  string    `json:"remote_digest,omitempty"`
	ReferenceURL  string    `json:"reference_url,omitempty"`
	SourceURL     string    `json:"source_url,omitempty"`
	TargetImage   string    `json:"target_image,omitempty"`
	CheckedAt     time.Time `json:"checked_at"`
	Error         string    `json:"error,omitempty"`
}

type cacheEntry struct {
	result  Result
	expires time.Time
}

type Checker struct {
	client *http.Client
	ttl    time.Duration

	mu    sync.Mutex
	cache map[string]cacheEntry
}

func New(ttl time.Duration) *Checker {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &Checker{
		client: &http.Client{Timeout: 20 * time.Second},
		ttl:    ttl,
		cache:  map[string]cacheEntry{},
	}
}

func Parse(imageRef string) (Reference, error) {
	ref := strings.TrimSpace(imageRef)
	if ref == "" {
		return Reference{}, fmt.Errorf("empty image reference")
	}
	if strings.Contains(ref, "@sha256:") || strings.HasPrefix(ref, "sha256:") {
		return Reference{}, fmt.Errorf("digest references are not checked")
	}
	if strings.HasPrefix(ref, "docker.io/") {
		ref = strings.TrimPrefix(ref, "docker.io/")
	}

	registry := "registry-1.docker.io"
	repository := ref
	if i := strings.Index(ref, "/"); i > 0 {
		first := ref[:i]
		if strings.Contains(first, ".") || strings.Contains(first, ":") || first == "localhost" {
			registry = first
			repository = ref[i+1:]
		}
	}

	tag := "latest"
	if i := strings.LastIndex(repository, ":"); i > 0 && !strings.Contains(repository[i+1:], "/") {
		tag = repository[i+1:]
		repository = repository[:i]
	}
	if registry == "registry-1.docker.io" && !strings.Contains(repository, "/") {
		repository = "library/" + repository
	}
	mapped, ok := supportedRegistries[registry]
	if !ok {
		return Reference{}, fmt.Errorf("registry %q is not supported for update checks", registry)
	}
	registry = mapped
	if !repoPattern.MatchString(repository) || strings.Contains(repository, "..") {
		return Reference{}, fmt.Errorf("invalid image repository %q", repository)
	}
	if !tagPattern.MatchString(tag) {
		return Reference{}, fmt.Errorf("invalid image tag %q", tag)
	}
	return Reference{Registry: registry, Repository: repository, Tag: tag}, nil
}

func (c *Checker) Forget(imageRef string) {
	c.mu.Lock()
	delete(c.cache, imageRef)
	c.mu.Unlock()
}

func (c *Checker) Cached(imageRef string) (Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.cache[imageRef]
	if !ok || time.Now().After(entry.expires) {
		return Result{}, false
	}
	return entry.result, true
}

func (c *Checker) Check(ctx context.Context, imageRef string, localDigests []string, sourceURL string, force bool) Result {
	if !force {
		if result, ok := c.Cached(imageRef); ok {
			return result
		}
	}
	result := c.check(ctx, imageRef, localDigests, sourceURL)
	ttl := c.ttl
	if result.Error != "" {
		ttl = time.Hour
	}
	c.mu.Lock()
	c.cache[imageRef] = cacheEntry{result: result, expires: time.Now().Add(ttl)}
	c.mu.Unlock()
	return result
}

func (c *Checker) check(ctx context.Context, imageRef string, localDigests []string, sourceURL string) Result {
	result := Result{CheckedAt: time.Now().UTC(), SourceURL: sourceURL}
	ref, err := Parse(imageRef)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.CurrentTag = ref.Tag
	remoteDigest, err := c.manifestDigest(ctx, ref, ref.Tag)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.RemoteDigest = remoteDigest

	if !versionTag(ref.Tag) {
		if len(localDigests) == 0 {
			result.Error = "local image digest unavailable"
			return result
		}
		// A tag can be re-published with the same image content: Docker keeps
		// every repo digest that already resolved to the local image. Compare
		// against the whole set, not only the first entry, otherwise the tag
		// looks permanently outdated.
		if match := matchingDigest(localDigests, remoteDigest); match != "" {
			result.CurrentDigest = match
			result.HasUpdate = false
			return result
		}
		result.CurrentDigest = localDigests[0]
		result.HasUpdate = true
		result.LatestTag = ref.Tag
		result.TargetImage = formatTargetImage(ref, ref.Tag)
		result.ReferenceURL = referenceURL(ref, ref.Tag)
		return result
	}

	currentBase, currentSuffix, _ := versionParts(ref.Tag)
	digestKnown := len(localDigests) > 0
	digestMatch := ""
	if digestKnown {
		digestMatch = matchingDigest(localDigests, remoteDigest)
		if digestMatch != "" {
			result.CurrentDigest = digestMatch
		} else {
			result.CurrentDigest = localDigests[0]
		}
	}

	tags, err := c.listTags(ctx, ref)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	var best string
	var bestParts []int
	for _, tag := range tags {
		if tag == ref.Tag {
			continue
		}
		parts, suffix, ok := versionParts(tag)
		if !ok || suffix != currentSuffix {
			continue
		}
		// Only propose tags with the same shape and the same major version.
		// This keeps a pinned `postgres:16-alpine` on 16.x instead of jumping
		// to a new major release, which usually requires a manual migration.
		if len(parts) != len(currentBase) || parts[0] != currentBase[0] {
			continue
		}
		if compareVersions(parts, currentBase) <= 0 {
			continue
		}
		if best == "" || compareVersions(parts, bestParts) > 0 {
			best = tag
			bestParts = parts
		}
	}
	if best != "" {
		result.HasUpdate = true
		result.LatestTag = best
		result.TargetImage = formatTargetImage(ref, best)
		result.ReferenceURL = referenceURL(ref, best)
		return result
	}

	// No newer version tag: the tag itself may have been re-published with new
	// content (moving tags such as `16-alpine` or a rebuilt release).
	if digestKnown && digestMatch == "" {
		result.HasUpdate = true
		result.LatestTag = ref.Tag
		result.TargetImage = formatTargetImage(ref, ref.Tag)
		result.ReferenceURL = referenceURL(ref, ref.Tag)
		return result
	}

	result.HasUpdate = false
	return result
}

func versionTag(tag string) bool {
	_, _, ok := versionParts(tag)
	return ok
}

func versionParts(tag string) ([]int, string, bool) {
	match := versionTagRE.FindStringSubmatch(tag)
	if match == nil {
		return nil, "", false
	}
	rawParts := strings.Split(match[1], ".")
	parts := make([]int, 0, len(rawParts))
	for _, raw := range rawParts {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return nil, "", false
		}
		parts = append(parts, value)
	}
	return parts, match[2], true
}

func compareVersions(a, b []int) int {
	length := len(a)
	if len(b) > length {
		length = len(b)
	}
	for i := 0; i < length; i++ {
		av, bv := 0, 0
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}
	return 0
}

type tokenResponse struct {
	Token       string `json:"token"`
	AccessToken string `json:"access_token"`
}

func (c *Checker) doRegistry(ctx context.Context, method, rawURL, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusUnauthorized {
		return resp, nil
	}
	challenge := resp.Header.Get("WWW-Authenticate")
	_ = resp.Body.Close()
	realm, service, scope := parseBearer(challenge)
	if realm == "" {
		return nil, fmt.Errorf("registry authentication required")
	}
	token, err := c.getToken(ctx, realm, service, scope)
	if err != nil {
		return nil, err
	}
	req, err = http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	return c.client.Do(req)
}

func parseBearer(challenge string) (realm, service, scope string) {
	if !strings.HasPrefix(strings.ToLower(challenge), "bearer ") {
		return "", "", ""
	}
	for _, match := range bearerPartRE.FindAllStringSubmatch(challenge, -1) {
		switch strings.ToLower(match[1]) {
		case "realm":
			realm = match[2]
		case "service":
			service = match[2]
		case "scope":
			scope = match[2]
		}
	}
	return realm, service, scope
}

func (c *Checker) getToken(ctx context.Context, realm, service, scope string) (string, error) {
	parsed, err := url.Parse(realm)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	if service != "" {
		query.Set("service", service)
	}
	if scope != "" {
		query.Set("scope", scope)
	}
	parsed.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("registry token HTTP %d", resp.StatusCode)
	}
	var token tokenResponse
	if err := json.Unmarshal(body, &token); err != nil {
		return "", err
	}
	if token.Token != "" {
		return token.Token, nil
	}
	if token.AccessToken != "" {
		return token.AccessToken, nil
	}
	return "", fmt.Errorf("registry token missing")
}

func (c *Checker) manifestDigest(ctx context.Context, ref Reference, tag string) (string, error) {
	rawURL := fmt.Sprintf("https://%s/v2/%s/manifests/%s", ref.Registry, ref.Repository, url.PathEscape(tag))
	resp, err := c.doRegistry(ctx, http.MethodGet, rawURL, manifestAccept)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("manifest HTTP %d", resp.StatusCode)
	}
	if digest := resp.Header.Get("Docker-Content-Digest"); digest != "" {
		return digest, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	sum := sha256.Sum256(body)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func (c *Checker) listTags(ctx context.Context, ref Reference) ([]string, error) {
	rawURL := fmt.Sprintf("https://%s/v2/%s/tags/list?n=1000", ref.Registry, ref.Repository)
	var tags []string
	for page := 0; page < 10 && rawURL != ""; page++ {
		resp, err := c.doRegistry(ctx, http.MethodGet, rawURL, "application/json")
		if err != nil {
			return nil, err
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		next := nextLink(resp.Header.Get("Link"))
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("tags HTTP %d", resp.StatusCode)
		}
		var payload struct {
			Tags []string `json:"tags"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, err
		}
		tags = append(tags, payload.Tags...)
		if next == "" {
			break
		}
		if strings.HasPrefix(next, "http") {
			rawURL = next
		} else {
			parsed, err := url.Parse(next)
			if err != nil {
				break
			}
			base, _ := url.Parse(fmt.Sprintf("https://%s", ref.Registry))
			rawURL = base.ResolveReference(parsed).String()
		}
	}
	sort.Strings(tags)
	return tags, nil
}

func nextLink(header string) string {
	for _, part := range strings.Split(header, ",") {
		if !strings.Contains(part, `rel="next"`) {
			continue
		}
		start := strings.Index(part, "<")
		end := strings.Index(part, ">")
		if start >= 0 && end > start {
			return part[start+1 : end]
		}
	}
	return ""
}

func referenceURL(ref Reference, tag string) string {
	switch ref.Registry {
	case "registry-1.docker.io":
		if strings.HasPrefix(ref.Repository, "library/") {
			return "https://hub.docker.com/_/" + strings.TrimPrefix(ref.Repository, "library/") + "/tags?name=" + url.QueryEscape(tag)
		}
		return "https://hub.docker.com/r/" + ref.Repository + "/tags?name=" + url.QueryEscape(tag)
	case "ghcr.io":
		parts := strings.Split(ref.Repository, "/")
		if len(parts) >= 2 {
			return fmt.Sprintf("https://github.com/%s/%s/pkgs/container/%s", parts[0], parts[1], parts[len(parts)-1])
		}
		return "https://github.com/" + ref.Repository
	case "quay.io":
		return "https://quay.io/repository/" + ref.Repository + "?tab=tags"
	case "lscr.io":
		if strings.HasPrefix(ref.Repository, "linuxserver/") {
			return "https://github.com/linuxserver/docker-" + strings.TrimPrefix(ref.Repository, "linuxserver/") + "/releases"
		}
		return "https://docs.linuxserver.io/"
	case "mcr.microsoft.com":
		return "https://mcr.microsoft.com/en-us/artifact/" + ref.Repository
	default:
		return "https://" + ref.Registry + "/" + ref.Repository
	}
}

func matchingDigest(localDigests []string, remoteDigest string) string {
	for _, digest := range localDigests {
		if strings.TrimSpace(digest) == remoteDigest {
			return remoteDigest
		}
	}
	return ""
}

func formatTargetImage(ref Reference, tag string) string {
	if ref.Registry == "registry-1.docker.io" {
		return "docker.io/" + ref.Repository + ":" + tag
	}
	return ref.Registry + "/" + ref.Repository + ":" + tag
}
