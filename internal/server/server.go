package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/inventory"
	"github.com/clawpai/CDT-ecs/internal/notify"
	"github.com/clawpai/CDT-ecs/internal/store"
	"github.com/clawpai/CDT-ecs/internal/worker"
)

type Server struct {
	cdtLocks             [32]sync.Mutex
	Store                *store.Store
	Cloud                cloud.Client
	CloudFactory         func(app.Account) cloud.Client
	DataDir              string
	Template             string
	SetupToken           string
	CookieSecure         bool
	Log                  *log.Logger
	mu                   sync.Mutex
	backupMu             sync.Mutex
	proxyMu              sync.RWMutex
	rateMu               sync.Mutex
	rateBuckets          map[string][]int64
	rateOps              uint64
	lastRateSweepAt      int64
	probeEnforceInFlight sync.Map
	assetMu              sync.RWMutex
	assetCache           map[string]cachedAsset
	previews             map[string]map[string]any
	trustedProxies       []*net.IPNet

	releaseMu               sync.Mutex
	releaseCache            *ReleaseStatus
	releaseCacheAt          time.Time
	releaseForceAt          time.Time
	ReleaseGHCRBaseURL      string
	ReleaseGitHubAPIBaseURL string
	ReleaseHTTPClient       *http.Client
	FXFetcher               func(context.Context, time.Time) (app.FXQuote, error)
	fxRefreshInFlight       atomic.Bool
	verifyDNSFunc           func(ctx context.Context, fqdn, recordType string, expectedIPs []string, proxied bool) (*notify.DoHVerifyResult, error)
	startedAt               time.Time
}

type cachedAsset struct {
	gz          []byte
	etag        string
	contentType string
	modNano     int64
	size        int64
}

var gzipWriterPool = sync.Pool{
	New: func() any {
		gw, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		return gw
	},
}

func New(st *store.Store, dataDir, templatePath, setupToken string, client cloud.Client) *Server {
	setupToken = strings.TrimSpace(setupToken)
	if setupToken == "" && (st == nil || !st.IsInitialized()) {
		setupToken = randomToken(24)
		log.Printf("ECS_SETUP_TOKEN 未设置，本次初始化 token: %s", setupToken)
	}
	srv := &Server{
		Store:       st,
		DataDir:     dataDir,
		Template:    templatePath,
		SetupToken:  setupToken,
		Cloud:       client,
		Log:         log.Default(),
		rateBuckets: map[string][]int64{},
		previews:    map[string]map[string]any{},
		startedAt:   time.Now(),
	}
	srv.SetTrustedProxies("127.0.0.1/8,::1/128")
	return srv
}

func (s *Server) SetTrustedProxies(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	var nets []*net.IPNet
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, cidr, err := net.ParseCIDR(entry); err == nil {
				nets = append(nets, cidr)
			}
		} else if ip := net.ParseIP(entry); ip != nil {
			bits := 128
			if ip.To4() != nil {
				ip = ip.To4()
				bits = 32
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	if len(nets) > 0 {
		s.proxyMu.Lock()
		s.trustedProxies = nets
		s.proxyMu.Unlock()
	}
}

func (s *Server) ipInTrustedProxies(ip net.IP) bool {
	if ip == nil {
		return false
	}
	s.proxyMu.RLock()
	proxies := s.trustedProxies
	s.proxyMu.RUnlock()
	for _, cidr := range proxies {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) isTrustedProxy(r *http.Request) bool {
	if r == nil {
		return false
	}
	return s.ipInTrustedProxies(net.ParseIP(rawRemoteIP(r)))
}

func (s *Server) remoteIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if s.isTrustedProxy(r) {
		if xffValues := r.Header.Values("X-Forwarded-For"); len(xffValues) > 0 {
			rawXFF := strings.TrimSpace(strings.Join(xffValues, ","))
			if rawXFF != "" {
				parts := strings.Split(rawXFF, ",")
				for i := len(parts) - 1; i >= 0; i-- {
					ip := net.ParseIP(strings.TrimSpace(parts[i]))
					if ip == nil {
						continue
					}
					if !s.ipInTrustedProxies(ip) {
						return ip.String()
					}
				}
				return rawRemoteIP(r)
			}
		} else if rawXRI := strings.TrimSpace(r.Header.Get("X-Real-IP")); rawXRI != "" {
			if ip := net.ParseIP(rawXRI); ip != nil {
				return ip.String()
			}
		}
	}
	return rawRemoteIP(r)
}

const (
	maxRateBuckets    = 4096
	rateSweepInterval = int64(10 * time.Second)
)

func (s *Server) pruneRateLocked(bucket string, cutoff int64, now int64) []int64 {
	if s.rateBuckets == nil {
		s.rateBuckets = map[string][]int64{}
	}
	s.rateOps++
	if (s.rateOps%128 == 0 || len(s.rateBuckets) > 1024) && (s.lastRateSweepAt == 0 || now-s.lastRateSweepAt >= rateSweepInterval) {
		// Sweep buckets older than 5 minutes at most once per 10s to bound memory under floods.
		s.lastRateSweepAt = now
		sweepCutoff := now - int64(5*time.Minute)
		for k, stamps := range s.rateBuckets {
			idx := 0
			for idx < len(stamps) && stamps[idx] <= sweepCutoff {
				idx++
			}
			if idx >= len(stamps) {
				delete(s.rateBuckets, k)
			} else if idx > 0 {
				s.rateBuckets[k] = append([]int64(nil), stamps[idx:]...)
			}
		}
	}
	stamps := s.rateBuckets[bucket]
	idx := 0
	for idx < len(stamps) && stamps[idx] <= cutoff {
		idx++
	}
	if idx >= len(stamps) {
		delete(s.rateBuckets, bucket)
		return nil
	}
	if idx > 0 {
		stamps = append([]int64(nil), stamps[idx:]...)
		s.rateBuckets[bucket] = stamps
	}
	return stamps
}

func (s *Server) ensureRateCapacityLocked(now int64) {
	if len(s.rateBuckets) < maxRateBuckets {
		return
	}
	sweepCutoff := now - int64(5*time.Minute)
	for k, stamps := range s.rateBuckets {
		if len(stamps) == 0 || stamps[len(stamps)-1] <= sweepCutoff {
			delete(s.rateBuckets, k)
		}
	}
	target := maxRateBuckets - 256
	if len(s.rateBuckets) <= target {
		return
	}
	type bucketAge struct {
		key  string
		last int64
	}
	ages := make([]bucketAge, 0, len(s.rateBuckets))
	for k, stamps := range s.rateBuckets {
		var last int64
		if len(stamps) > 0 {
			last = stamps[len(stamps)-1]
		}
		ages = append(ages, bucketAge{key: k, last: last})
	}
	sort.Slice(ages, func(i, j int) bool { return ages[i].last < ages[j].last })
	toRemove := len(s.rateBuckets) - target
	for i := 0; i < toRemove && i < len(ages); i++ {
		delete(s.rateBuckets, ages[i].key)
	}
}

func (s *Server) allowRate(bucket string, limit int, window time.Duration) bool {
	if limit <= 0 {
		return false
	}
	now := time.Now().UnixNano()
	cutoff := now - int64(window)
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	stamps := s.pruneRateLocked(bucket, cutoff, now)
	if len(stamps) >= limit {
		return false
	}
	if _, exists := s.rateBuckets[bucket]; !exists {
		s.ensureRateCapacityLocked(now)
	}
	s.rateBuckets[bucket] = append(stamps, now)
	return true
}

func (s *Server) countRate(bucket string, window time.Duration) int {
	now := time.Now().UnixNano()
	cutoff := now - int64(window)
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	return len(s.pruneRateLocked(bucket, cutoff, now))
}

func (s *Server) recordRate(bucket string, window time.Duration) int {
	now := time.Now().UnixNano()
	cutoff := now - int64(window)
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	stamps := append(s.pruneRateLocked(bucket, cutoff, now), now)
	if _, exists := s.rateBuckets[bucket]; !exists {
		s.ensureRateCapacityLocked(now)
	}
	s.rateBuckets[bucket] = stamps
	return len(stamps)
}

type gzipResponseWriter struct {
	http.ResponseWriter
	writer      *gzip.Writer
	wroteHeader bool
}

func (w *gzipResponseWriter) WriteHeader(status int) {
	if !w.wroteHeader {
		w.wroteHeader = true
		contentType := w.Header().Get("Content-Type")
		if status != http.StatusNoContent && status != http.StatusNotModified && shouldGzip(contentType) && w.Header().Get("Content-Encoding") == "" {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Add("Vary", "Accept-Encoding")
			w.Header().Del("Content-Length")
			gw := gzipWriterPool.Get().(*gzip.Writer)
			gw.Reset(w.ResponseWriter)
			w.writer = gw
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *gzipResponseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.writer != nil {
		return w.writer.Write(data)
	}
	return w.ResponseWriter.Write(data)
}

func (w *gzipResponseWriter) Close() error {
	if w.writer != nil {
		err := w.writer.Close()
		w.writer.Reset(io.Discard)
		gzipWriterPool.Put(w.writer)
		w.writer = nil
		return err
	}
	return nil
}

func shouldGzip(contentType string) bool {
	contentType = strings.ToLower(contentType)
	return strings.HasPrefix(contentType, "text/") ||
		strings.HasPrefix(contentType, "application/javascript") ||
		strings.HasPrefix(contentType, "application/x-javascript") ||
		strings.HasPrefix(contentType, "application/json") ||
		strings.HasPrefix(contentType, "application/xml") ||
		strings.HasPrefix(contentType, "image/svg+xml")
}

func gzipHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.Header.Get("Range") != "" {
			next.ServeHTTP(w, r)
			return
		}
		compressed := &gzipResponseWriter{ResponseWriter: w}
		next.ServeHTTP(compressed, r)
		_ = compressed.Close()
	})
}

func (s *Server) Handler() http.Handler { return gzipHandler(http.HandlerFunc(s.handle)) }

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; connect-src 'self'; font-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")

	if r.URL.Path == "" || strings.Contains(r.URL.Path, "..") || strings.Contains(r.URL.Path, "\\") || path.Clean(r.URL.Path) != r.URL.Path {
		http.NotFound(w, r)
		return
	}

	if r.URL.Path == "/readyz" {
		s.ready(w)
		return
	}
	if r.URL.Path == "/healthz" {
		s.json(w, 200, map[string]any{"ok": true, "initialized": s.Store.IsInitialized(), "version": fallback(app.Version, "dev")})
		return
	}
	if r.URL.Path == "/metrics" {
		s.handleMetrics(w, r)
		return
	}
	if r.URL.Path == "/probe/install.sh" {
		s.handleProbeInstallScript(w, r)
		return
	}
	if r.URL.Path == "/api/probe/report" {
		s.handleProbeReport(w, r)
		return
	}
	if r.URL.Path == "/api/probe/config" {
		s.handleProbeConfig(w, r)
		return
	}
	if r.URL.Path == "/api/probe/uninstall" {
		s.handleProbeUninstall(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/v1/") {
		s.handleV1API(w, r)
		return
	}

	action := r.URL.Query().Get("action")
	if action == "" && (r.URL.Path == "/" || r.URL.Path == "/index.html" || r.URL.Path == "/index.php") {
		s.serveTemplate(w, r)
		return
	}
	if action == "" && r.URL.Path == "/favicon.ico" {
		s.serveFavicon(w, r)
		return
	}
	if action == "" && strings.HasPrefix(r.URL.Path, "/static/") {
		s.serveStatic(w, r)
		return
	}
	if action == "" {
		http.NotFound(w, r)
		return
	}

	switch action {
	case "view":
		s.serveTemplate(w, r)
	case "check_init":
		s.checkInit(w)
	case "setup":
		s.setup(w, r)
	case "login":
		s.login(w, r)
	case "check_login":
		s.checkLogin(w, r)
	case "passkey_status":
		s.passkeyStatus(w)
	case "passkey_login_start":
		s.passkeyLoginStart(w, r)
	case "passkey_login_finish":
		s.passkeyLoginFinish(w, r)
	case "brand_logo":
		s.brandLogo(w)
	default:
		if !s.authenticated(r) {
			s.error(w, http.StatusForbidden, "请先登录后再操作")
			return
		}
		if s.mutating(action) {
			if r.Method != http.MethodPost {
				s.error(w, http.StatusMethodNotAllowed, "该操作仅支持 POST 请求")
				return
			}
			if !s.csrfOK(w, r) {
				return
			}
		}
		s.authenticatedAction(w, r, action)
	}
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	if strings.TrimSpace(s.Template) == "" || strings.Contains(r.URL.Path, "..") || strings.Contains(r.URL.Path, "\\") || path.Clean(r.URL.Path) != r.URL.Path {
		http.NotFound(w, r)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, "/static/")
	if rel == "" || strings.HasSuffix(rel, "/") || strings.HasPrefix(rel, "/") {
		http.NotFound(w, r)
		return
	}
	staticDir := filepath.Join(filepath.Dir(s.Template), "static")
	root, err := os.OpenRoot(staticDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(rel, ".css") || strings.HasSuffix(rel, ".js") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	ctype := mime.TypeByExtension(filepath.Ext(rel))
	if r.Header.Get("Range") == "" && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && shouldGzip(ctype) && info.Size() > 0 && info.Size() <= 1536*1024 {
		cacheKey := "st:" + staticDir + "/" + rel
		modNano, sz := info.ModTime().UnixNano(), info.Size()
		s.assetMu.RLock()
		entry, ok := s.assetCache[cacheKey]
		s.assetMu.RUnlock()
		if !ok || entry.modNano != modNano || entry.size != sz {
			if raw, readErr := io.ReadAll(f); readErr == nil {
				if gz, gzErr := compressGzipBytes(raw); gzErr == nil {
					sum := sha256.Sum256(raw)
					entry = cachedAsset{
						gz:          gz,
						etag:        `"` + hex.EncodeToString(sum[:8]) + `"`,
						contentType: ctype,
						modNano:     modNano,
						size:        sz,
					}
					s.putCachedAsset(cacheKey, entry)
					ok = true
				}
			}
		}
		if ok {
			w.Header().Set("Content-Type", entry.contentType)
			w.Header().Set("ETag", entry.etag)
			w.Header().Set("Last-Modified", info.ModTime().UTC().Format(http.TimeFormat))
			if etagMatches(r.Header.Get("If-None-Match"), entry.etag) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Add("Vary", "Accept-Encoding")
			w.Header().Set("Content-Length", strconv.Itoa(len(entry.gz)))
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			_, _ = w.Write(entry.gz)
			return
		}
		_, _ = f.Seek(0, io.SeekStart)
	}
	http.ServeContent(w, r, filepath.Base(rel), info.ModTime(), f)
}

func compressGzipBytes(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	gw := gzipWriterPool.Get().(*gzip.Writer)
	gw.Reset(&buf)
	_, err := gw.Write(raw)
	closeErr := gw.Close()
	gw.Reset(io.Discard)
	gzipWriterPool.Put(gw)
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), closeErr
}

func (s *Server) putCachedAsset(key string, entry cachedAsset) {
	s.assetMu.Lock()
	if s.assetCache == nil || len(s.assetCache) >= 96 {
		s.assetCache = make(map[string]cachedAsset, 32)
	}
	s.assetCache[key] = entry
	s.assetMu.Unlock()
}

func etagMatches(header, etag string) bool {
	if header == "" || etag == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), "W/"))
		if part == "*" || part == etag {
			return true
		}
	}
	return false
}

func (s *Server) serveTemplate(w http.ResponseWriter, r *http.Request) {
	info, err := os.Stat(s.Template)
	if err != nil || info.IsDir() {
		s.error(w, 500, "模板读取失败")
		return
	}
	assetVersion := strings.TrimSpace(app.Commit)
	if assetVersion == "" || assetVersion == "dev" {
		assetVersion = fmt.Sprintf("%s-%d", fallback(app.Version, "dev"), info.ModTime().Unix())
	}
	if assetVersion == "" {
		assetVersion = "dev"
	}
	wantGzip := r != nil && r.Header.Get("Range") == "" && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
	cacheKey := "tpl:" + s.Template + ":" + assetVersion
	modNano, sz := info.ModTime().UnixNano(), info.Size()
	s.assetMu.RLock()
	entry, ok := s.assetCache[cacheKey]
	s.assetMu.RUnlock()
	var rawData []byte
	if !ok || entry.modNano != modNano || entry.size != sz || !wantGzip {
		raw, readErr := os.ReadFile(s.Template)
		if readErr != nil {
			s.error(w, 500, "模板读取失败")
			return
		}
		rawData = bytes.ReplaceAll(raw, []byte("__ASSET_VERSION__"), []byte(assetVersion))
		if !ok || entry.modNano != modNano || entry.size != sz {
			sum := sha256.Sum256(rawData)
			etag := `"` + hex.EncodeToString(sum[:8]) + `"`
			if gz, gzErr := compressGzipBytes(rawData); gzErr == nil {
				entry = cachedAsset{gz: gz, etag: etag, contentType: "text/html; charset=utf-8", modNano: modNano, size: sz}
				s.putCachedAsset(cacheKey, entry)
				ok = true
			} else {
				entry = cachedAsset{etag: etag, contentType: "text/html; charset=utf-8", modNano: modNano, size: sz}
			}
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", entry.etag)
	if r != nil && etagMatches(r.Header.Get("If-None-Match"), entry.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if wantGzip && ok && len(entry.gz) > 0 {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		w.Header().Set("Content-Length", strconv.Itoa(len(entry.gz)))
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write(entry.gz)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(rawData)))
	if r != nil && r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(rawData)
}
func (s *Server) serveFavicon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	if strings.TrimSpace(s.Template) == "" {
		http.NotFound(w, r)
		return
	}
	staticDir := filepath.Join(filepath.Dir(s.Template), "static")
	root, err := os.OpenRoot(staticDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	data, err := root.ReadFile("favicon.ico")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/x-icon")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(data)
}

func validLogoPreset(id string) string {
	switch strings.TrimSpace(id) {
	case "umaru", "play", "wave", "nap", "wink", "chips", "cola", "star", "shades", "book", "laptop", "coin", "clock", "shield", "tools", "blush":
		return strings.TrimSpace(id)
	default:
		return "umaru"
	}
}

func (s *Server) saveLogoPreset(w http.ResponseWriter, data map[string]any) {
	preset := validLogoPreset(stringValue(data["preset"]))
	if err := s.Store.SetSetting("app_logo_preset", preset); err != nil {
		s.error(w, http.StatusInternalServerError, "保存全局 Logo 预设失败")
		return
	}
	if bool01(data["clearCustom"]) == "1" {
		_ = s.Store.SetSetting("app_logo_url", "")
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "preset": preset})
}

func (s *Server) checkInit(w http.ResponseWriter) {
	passkeyCount := s.Store.PasskeyCount()
	s.json(w, 200, map[string]any{
		"initialized":            s.Store.IsInitialized(),
		"password_login_enabled": s.passwordLoginEnabled(),
		"passkey_enabled":        passkeyCount > 0,
		"passkey_count":          passkeyCount,
		"brand": map[string]any{
			"name":        s.Store.GetSetting("app_name", "ECS 控制台"),
			"logo_url":    s.Store.GetSetting("app_logo_url", ""),
			"logo_preset": validLogoPreset(s.Store.GetSetting("app_logo_preset", "umaru")),
		},
	})
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.error(w, http.StatusMethodNotAllowed, "该操作仅支持 POST 请求")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Store.IsInitialized() {
		s.error(w, http.StatusForbidden, "系统已完成初始化")
		return
	}
	ip := s.remoteIP(r)
	if s.Store.RecentLoginFailures(ip, time.Minute) >= 10 || s.countRate("auth_fail:ip:"+ip, time.Minute) >= 10 {
		s.error(w, http.StatusTooManyRequests, "尝试过于频繁，请稍后再试")
		return
	}
	supplied := strings.TrimSpace(r.Header.Get("X-Setup-Token"))
	expected := strings.TrimSpace(s.SetupToken)
	suppliedHash := sha256.Sum256([]byte(supplied))
	expectedHash := sha256.Sum256([]byte(expected))
	if expected == "" || subtle.ConstantTimeCompare(suppliedHash[:], expectedHash[:]) != 1 {
		s.Store.RecordLoginFailure(ip)
		s.recordRate("auth_fail:ip:"+ip, time.Minute)
		s.error(w, http.StatusForbidden, "初始化 token 无效")
		return
	}
	data, err := readJSON(r)
	if err != nil {
		s.error(w, 400, err.Error())
		return
	}
	password := stringValue(data["admin_password"])
	if len(password) < 6 || len(password) > 72 {
		s.error(w, 400, "管理员密码需要 6 到 72 字节")
		return
	}
	threshold := number(data["traffic_threshold"], 95)
	if threshold < 1 || threshold > 100 {
		s.error(w, 400, "流量阈值必须在 1 到 100 之间")
		return
	}
	cfgData := make(map[string]any, len(data)+2)
	for k, v := range data {
		cfgData[k] = v
	}
	cfgData["admin_password"] = password
	cfgData["traffic_threshold"] = threshold
	if err := s.saveConfig(cfgData); err != nil {
		s.error(w, 400, "初始化配置保存失败: "+err.Error())
		return
	}
	s.Store.ClearLoginFailures(ip)
	s.createSession(w, r)
	s.json(w, 200, map[string]any{"success": true})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.error(w, http.StatusMethodNotAllowed, "该操作仅支持 POST 请求")
		return
	}
	if !s.passwordLoginEnabled() {
		s.error(w, http.StatusForbidden, "密码登录已关闭，请使用 Passkey 登录")
		return
	}
	ip := s.remoteIP(r)
	if s.Store.RecentLoginFailures(ip, time.Minute) >= 10 || s.countRate("auth_fail:ip:"+ip, time.Minute) >= 10 {
		s.error(w, 429, "登录尝试过于频繁")
		return
	}
	data, err := readJSON(r)
	if err != nil {
		s.error(w, 400, err.Error())
		return
	}
	if !s.Store.CheckAdminPassword(stringValue(data["password"])) {
		s.Store.RecordLoginFailure(ip)
		s.recordRate("auth_fail:ip:"+ip, time.Minute)
		s.json(w, 200, map[string]any{"success": false, "message": "密码错误"})
		return
	}
	s.Store.ClearLoginFailures(ip)
	s.createSession(w, r)
	s.json(w, 200, map[string]any{"success": true})
}

func (s *Server) checkLogin(w http.ResponseWriter, r *http.Request) {
	csrf, ok := s.session(r)
	if ok && csrf != "" {
		// A page reload loses the in-memory token. Expose the persisted session
		// token through the same header used by login and setup.
		w.Header().Set("X-CSRF-Token", csrf)
	}
	s.json(w, 200, map[string]any{"logged_in": ok, "csrf_token": csrf})
}
func (s *Server) brandLogo(w http.ResponseWriter) {
	for _, ext := range []string{"png", "jpg", "webp"} {
		p := filepath.Join(s.DataDir, "brand-logo."+ext)
		if st, err := os.Stat(p); err == nil && st.Size() <= 2<<20 {
			w.Header().Set("Content-Type", mime.TypeByExtension("."+ext))
			w.Header().Set("Cache-Control", "public,max-age=86400")
			data, readErr := os.ReadFile(p)
			if readErr != nil {
				http.Error(w, "not found", 404)
				return
			}
			_, _ = w.Write(data)
			return
		}
	}
	http.NotFound(w, nil)
}

func (s *Server) authenticatedAction(w http.ResponseWriter, r *http.Request, action string) {
	// Multipart uploads must be parsed before anything reads r.Body. JSON
	// decoding a multipart request would consume the file stream.
	if action == "upload_logo" {
		s.uploadLogo(w, r)
		return
	}
	if action == "restore_backup" {
		s.restoreBackup(w, r)
		return
	}
	if action == "preview_backup" {
		s.previewBackup(w, r)
		return
	}
	if action == "passkey_register_finish" {
		s.passkeyRegisterFinish(w, r)
		return
	}
	data, decodeErr := readJSON(r)
	if decodeErr != nil && (s.mutating(action) || action == "generate_ram_policy") {
		s.error(w, 400, decodeErr.Error())
		return
	}
	switch action {
	case "upload_backup":
		if err := s.remoteBackup(r.Context(), true); err != nil {
			s.error(w, 400, err.Error())
			return
		}
		s.json(w, 200, map[string]any{"success": true})
	case "discover_regions":
		s.discoverRegions(w, r, data)
	case "simulate_traffic":
		s.simulate(w, data)
	case "get_insights":
		s.insights(w, r)
	case "save_insights":
		s.saveInsights(w, data)
	case "refresh_fx_rate":
		s.refreshFXRate(w, r)
	case "set_maintenance":
		s.maintenance(w, data)
	case "recent_tasks":
		s.recentTasks(w)
	case "get_status":
		s.status(w)
	case "get_config":
		s.config(w)
	case "create_backup":
		s.createBackup(w, r, data)
	case "passkey_register_start":
		s.passkeyRegisterStart(w, r)
	case "version_info":
		s.versionInfo(w, r)
	case "get_overview_charts":
		s.overviewCharts(w, r.URL.Query().Get("groupKey"))
	case "get_probe":
		s.getProbeAction(w, r, data)
	case "create_probe_token":
		s.createProbeTokenAction(w, r, data)
	case "set_probe_mode":
		s.setProbeModeAction(w, data)
	case "delete_probe":
		s.deleteProbeAction(w, data)
	case "calibrate_probe":
		s.calibrateProbeAction(w, r, data)
	case "verify_dns_record":
		s.verifyDNSRecord(w, r, data)
	case "get_account_assets":
		s.getAccountAssets(w, r, data)
	case "estimate_ecs_price":
		s.estimateECSPrice(w, r, data)
	case "get_spot_price_radar":
		s.getSpotPriceRadar(w, r, data)
	case "get_security_group_rules":
		s.getSecurityGroupRules(w, r, data)
	case "add_security_group_rule":
		s.addSecurityGroupRule(w, r, data)
	case "revoke_security_group_rule":
		s.revokeSecurityGroupRule(w, r, data)
	case "modify_instance_attr":
		s.modifyInstanceAttr(w, r, data)
	case "set_auto_release_time":
		s.setAutoReleaseTime(w, r, data)
	case "list_instance_snapshots":
		s.listInstanceSnapshots(w, r, data)
	case "create_temp_snapshot":
		s.createTempSnapshot(w, r, data)
	case "reset_disk_snapshot":
		s.resetDiskSnapshot(w, r, data)
	case "replace_system_disk":
		s.replaceSystemDiskAction(w, r, data)
	case "cloud_assistant_status":
		s.cloudAssistantStatus(w, r, data)
	case "cloud_assistant_exec":
		s.cloudAssistantExec(w, r, data)
	case "get_instance_metrics":
		s.getInstanceMetrics(w, r, data)
	case "simulate_budget_rotation":
		s.simulateBudgetRotation(w, r, data)
	case "batch_test_accounts":
		s.batchTestAccounts(w, r, stringValue(data["goal"]))
	case "save_logo_preset":
		s.saveLogoPreset(w, data)
	case "save_instance_label":
		s.saveInstanceLabel(w, r, data)
	case "batch_label_instances":
		s.batchLabelInstances(w, data)
	case "save_account_group_label":
		s.saveAccountGroupLabel(w, data)
	case "get_cdt_diagnostics":
		s.getCDTDiagnostics(w, r, data)
	case "open_cdt_service":
		s.openCDTService(w, r, data)
	case "list_swas_instances":
		s.listSWASInstances(w)
	case "sync_swas_instances":
		s.syncSWASInstances(w, r, data)
	case "control_swas_instance":
		s.controlSWASInstance(w, r, data)
	case "save_swas_guard":
		s.saveSWASGuard(w, data)
	case "list_swas_firewall":
		s.listSWASFirewall(w, r, data)
	case "add_swas_firewall":
		s.addSWASFirewall(w, r, data)
	case "delete_swas_firewall":
		s.deleteSWASFirewall(w, r, data)
	case "modify_instance_spec":
		s.modifyInstanceSpec(w, r, data)
	case "list_instance_disks":
		s.listInstanceDisks(w, r, data)
	case "resize_instance_disk":
		s.resizeInstanceDisk(w, r, data)
	case "list_key_pairs":
		s.listKeyPairs(w, r, data)
	case "create_key_pair":
		s.createKeyPair(w, r, data)
	case "import_key_pair":
		s.importKeyPair(w, r, data)
	case "attach_key_pair":
		s.attachKeyPair(w, r, data)
	case "detach_key_pair":
		s.detachKeyPair(w, r, data)
	case "list_self_images":
		s.listSelfImages(w, r, data)
	case "create_custom_image":
		s.createCustomImage(w, r, data)
	case "copy_custom_image":
		s.copyCustomImage(w, r, data)
	case "delete_custom_image":
		s.deleteCustomImage(w, r, data)
	case "save_account_v4_policy":
		s.saveAccountV4Policy(w, data)
	case "list_stock_watches":
		s.listStockWatches(w)
	case "save_stock_watch":
		s.saveStockWatch(w, data)
	case "delete_stock_watch":
		s.deleteStockWatch(w, data)
	case "check_stock_watch_now":
		s.checkStockWatchNow(w, r, data)
	case "generate_ram_policy":
		s.generateRAMPolicy(w, r, data)
	case "audit_ram_access_keys":
		s.auditRAMAccessKeys(w, r, data)
	case "batch_import_accounts":
		s.batchImportAccounts(w, data)
	case "export_diagnostics":
		s.exportDiagnostics(w)
	case "preview_eip_replace":
		s.previewEIPReplace(w, r, data)
	case "start_eip_replace":
		s.startEIPReplace(w, data)
	case "get_eip_replace":
		s.getEIPReplace(w, r, data)
	case "rollback_eip_replace":
		s.rollbackEIPReplace(w, data)
	case "retry_eip_replace":
		s.retryEIPReplace(w, data)
	case "release_old_eip":
		s.releaseOldEIP(w, data)
	case "get_keepalives":
		s.getKeepalives(w)
	case "save_keepalive":
		s.saveKeepalive(w, data)
	case "delete_keepalive":
		s.deleteKeepalive(w, data)
	case "set_preferred_stop_mode":
		s.setPreferredStopMode(w, data)
	case "reorder_instances":
		s.reorderInstances(w, data)
	case "balance_rotation_group":
		s.balanceRotationGroup(w, data)
	case "budget_rotation_group":
		s.budgetRotationGroup(w, data)
	case "probe_rotation_health":
		s.probeRotationHealth(w, r, data)
	case "rotation_wizard_preflight":
		s.rotationWizardPreflight(w, r, data)
	case "apply_rotation_wizard":
		s.applyRotationWizard(w, data)
	case "refresh_billing":
		s.refreshBilling(w, r, data)
	case "scan_orphan_resources":
		s.scanOrphanResources(w, r)
	case "cleanup_orphan_resource":
		s.cleanupOrphanResource(w, r, data)
	case "test_dns_connection":
		s.testDNSConnection(w, r, data)
	case "batch_instance_action":
		s.batchInstanceAction(w, r, data)
	case "list_passkeys":
		s.listPasskeys(w)
	case "rename_passkey":
		s.renamePasskey(w, data)
	case "delete_passkey":
		s.deletePasskey(w, data)
	case "get_dns_records":
		s.getDNSRecords(w)
	case "save_dns_record":
		s.saveDNSRecord(w, data)
	case "bind_dns_record":
		s.bindDNSRecord(w, data)
	case "delete_dns_record":
		s.deleteDNSRecord(w, data)
	case "reorder_dns_records":
		s.reorderDNSRecords(w, data)
	case "sync_dns_record":
		s.syncDNSRecord(w, data)
	case "sync_all_dns_records":
		s.syncAllDNSRecords(w)
	case "run_monitor_now":
		s.runMonitorNow(w)
	case "reboot_instance":
		s.rebootInstance(w, data)
	case "modify_bandwidth":
		s.modifyBandwidth(w, data)
	case "restore_throttled_bandwidth":
		s.restoreThrottledBandwidth(w, data)
	case "get_vnc_url":
		s.getVncURL(w, data)
	case "recover_soft_breaker":
		s.recoverSoftBreaker(w, data)
	case "get_spot_templates":
		s.getSpotTemplates(w)
	case "save_spot_template":
		s.saveSpotTemplate(w, data)
	case "delete_spot_template":
		s.deleteSpotTemplate(w, data)
	case "trigger_spot_rebuild":
		s.triggerSpotRebuild(w, data)
	case "get_rotation_groups":
		s.getRotationGroups(w)
	case "save_rotation_group":
		s.saveRotationGroup(w, data)
	case "delete_rotation_group":
		s.deleteRotationGroup(w, data)
	case "switch_rotation_group":
		s.switchRotationGroup(w, data)
	case "get_api_keys":
		s.getAPIKeys(w)
	case "create_api_key":
		s.createAPIKey(w, data)
	case "revoke_api_key":
		s.revokeAPIKey(w, data)
	case "get_sessions":
		s.getSessions(w, r)
	case "revoke_session":
		s.revokeSession(w, r, data)
	case "revoke_other_sessions":
		s.revokeOtherSessions(w, r)
	case "save_config":
		scope := stringValue(data["save_scope"])
		delete(data, "save_scope")
		if scope == "accounts" {
			if len(data) != 1 {
				s.error(w, 400, "账号保存不能包含系统设置")
				return
			}
			warnings, err := s.saveAccounts(data)
			if err != nil {
				s.error(w, 400, err.Error())
				return
			}
			s.json(w, 200, map[string]any{"success": true, "warnings": warnings})
			return
		}
		if scope == "settings" {
			if _, ok := data["Accounts"]; ok {
				s.error(w, 400, "系统设置保存不能包含账号列表")
				return
			}
		}
		if scope != "" && scope != "settings" {
			s.error(w, 400, "保存范围无效")
			return
		}
		if err := s.saveConfigWithSession(data, cookieID(r)); err != nil {
			s.error(w, 400, err.Error())
		} else {
			s.json(w, 200, map[string]any{"success": true})
		}
	case "get_logs":
		s.getLogs(w, r)
	case "clear_logs":
		s.clearLogs(w, data)
	case "get_history":
		id := int64(number(r.URL.Query().Get("id"), 0))
		if _, err := s.Store.Account(id, false); err != nil {
			s.error(w, 404, "账号不存在")
			return
		}
		history, err := s.Store.AccountHistory(id)
		if err != nil {
			s.error(w, 500, "历史流量读取失败")
			return
		}
		s.json(w, 200, map[string]any{"data": history})
	case "get_bill_details":
		s.billDetails(w, r, data)
	case "logout":
		s.logout(w, r)
	case "get_all_instances":
		s.status(w)
	case "sync_instances":
		s.syncAllInstances(w)
	case "preview_ecs_create":
		s.preview(w, r, data)
	case "get_ecs_disk_options":
		s.diskOptions(w, r, data)
	case "create_ecs":
		s.createTask(w, r, data)
	case "get_ecs_create_task":
		consume := r.Method == http.MethodPost && r.URL.Query().Get("peek") != "1"
		if consume && !s.csrfOK(w, r) {
			return
		}
		s.task(w, r, data, consume)
	case "consume_ecs_create_task":
		s.task(w, r, data, true)
	case "control_instance":
		s.control(w, data)
	case "delete_instance":
		s.deleteInstance(w, data)
	case "replace_instance_ip":
		s.replaceIP(w, data)
	case "refresh_account", "sync_account_group", "restore_schedule_block":
		if action == "refresh_account" {
			s.refreshAccount(w, data)
			return
		}
		if action == "sync_account_group" {
			s.syncGroupAction(w, data)
			return
		}
		if action == "restore_schedule_block" {
			if err := s.Store.SetGroupScheduleBlocked(stringValue(data["groupKey"]), false); err != nil {
				s.error(w, 500, "恢复定时任务失败")
				return
			}
			s.json(w, 200, map[string]any{"success": true})
			return
		}
		s.json(w, 200, map[string]any{"success": true})
	case "fetch_instances":
		s.fetchInstances(w, data)
	case "test_account":
		s.testAccount(w, r, data)
	case "send_test_email", "send_test_telegram", "send_test_webhook", "send_test_bark":
		s.testNotification(w, action, data)
	default:
		s.error(w, 404, "未知操作")
	}
}

func attachMonthlyCost(billing, cached map[string]any, site string) {
	// An old default CNY in an international bill is ambiguous until refreshed.
	if app.NormalizeSiteType(site) == "international" && cached["currency"] == "CNY" && cached["cost_currency"] == nil {
		return
	}
	billing["monthly_cost"] = cached["monthly_cost"]
	billing["cost_currency"] = cached["currency"]
	keys := []string{"pretax_gross", "invoice_discount", "deducted_by_coupons", "pretax_amount", "after_tax_amount", "payment_amount", "outstanding_amount", "by_product", "fetched_at"}
	if app.NormalizeSiteType(site) == "international" {
		keys = append(keys, "round_down_discount")
	}
	for _, k := range keys {
		if v, ok := cached[k]; ok && v != nil {
			billing[k] = v
		}
	}
}

func (s *Server) config(w http.ResponseWriter) {
	settings := s.Store.Settings()
	groups, _ := s.Store.LoadGroups()
	accounts, _ := s.Store.LoadAccounts(false)
	type metric struct {
		used         float64
		fallbackUsed float64
		hasFallback  bool
		count        int
		updated      int64
		status       string
		message      string
		accountID    int64
	}
	metrics := map[string]*metric{}
	for _, account := range accounts {
		key := account.GroupKey
		if key == "" {
			key = account.AccessKeyID + "|" + account.RegionID
		}
		m := metrics[key]
		if m == nil {
			m = &metric{status: "ok"}
			metrics[key] = m
		}
		if account.TrafficAPIStatus == "fallback_cdt" {
			// CDT is aggregated per AK/region, so repeated instance records must
			// not be summed into the group total.
			m.hasFallback = true
			if account.TrafficUsed > m.fallbackUsed {
				m.fallbackUsed = account.TrafficUsed
			}
		} else {
			m.used += account.TrafficUsed
		}
		m.count++
		if account.UpdatedAt > m.updated {
			m.updated = account.UpdatedAt
		}
		if account.TrafficAPIStatus != "" && account.TrafficAPIStatus != "ok" {
			m.status = account.TrafficAPIStatus
			m.message = account.TrafficAPIMessage
		}
		if m.accountID == 0 {
			m.accountID = account.ID
		}
	}
	for _, m := range metrics {
		if m.hasFallback {
			m.used = m.fallbackUsed
		}
	}
	result := map[string]any{
		"dry_run": settings["dry_run"] == "1", "admin_password": "********", "admin_password_set": s.Store.IsInitialized(),
		"password_login_enabled": settingBool(settings["password_login_enabled"], true),
		"passkey_count":          s.Store.PasskeyCount(),
		"traffic_warnings":       settings["traffic_warnings"], "traffic_threshold": numberString(settings["traffic_threshold"], 95),
		"shutdown_mode":           fallback(settings["shutdown_mode"], "KeepCharging"),
		"force_stop":              settings["force_stop"] == "1",
		"auto_throttle_enabled":   settings["auto_throttle_enabled"] == "1",
		"auto_throttle_percent":   numberString(settings["auto_throttle_percent"], 85),
		"auto_throttle_mbps":      numberString(settings["auto_throttle_mbps"], 50),
		"threshold_action":        fallback(settings["threshold_action"], "stop_and_notify"),
		"keep_alive":              settings["keep_alive"] == "1",
		"monthly_auto_start":      settings["monthly_auto_start"] == "1",
		"api_interval":            numberString(settings["api_interval"], 600),
		"reconcile_offset":        numberString(settings["reconcile_offset"], 0),
		"public_url":              settings["public_url"],
		"enable_billing":          settings["enable_billing"] == "1",
		"auto_orphan_audit":       settings["auto_orphan_audit"] == "1",
		"probe_offline_seconds":   numberString(settings["probe_offline_seconds"], 600),
		"alert_dedup_seconds":     numberString(settings["alert_dedup_seconds"], 0),
		"alert_storm_threshold":   numberString(settings["alert_storm_threshold"], 3),
		"cloud_assistant_enabled": settings["cloud_assistant_enabled"] == "1",
		"eip_verify_port":         numberString(settings["eip_verify_port"], 0),
		"eip_verify_proto":        fallback(settings["eip_verify_proto"], "tcp"),
		"bill_spike_pct":          numberString(settings["bill_spike_pct"], 200),
		"AppBrand":                map[string]any{"name": fallback(settings["app_name"], "ECS 控制台"), "logo_url": settings["app_logo_url"], "logo_preset": validLogoPreset(settings["app_logo_preset"])},
		"Notification":            notificationSettings(settings),
		"Ddns":                    map[string]any{"enabled": settings["ddns_enabled"] == "1", "provider": fallback(settings["ddns_provider"], "cloudflare"), "domain": settings["ddns_domain"], "cloudflare": map[string]any{"zone_id": settings["ddns_cf_zone_id"], "token": masked(settings["ddns_cf_token"]), "proxied": settings["ddns_cf_proxied"] == "1"}},
		"Accounts":                []any{},
	}
	s.integrationConfig(result, settings)
	items := result["Accounts"].([]any)
	for _, g := range groups {
		m := metrics[g.GroupKey]
		used := 0.0
		count := 0
		updated := int64(0)
		trafficStatus := "ok"
		trafficMessage := ""
		scope := "instance"
		var billing map[string]any
		cycle := app.BillingNow(time.Now()).Format("2006-01")
		bssScope := app.BillingScopeKey(g.AccessKeyID, g.SiteType)
		if m != nil {
			used, count, updated, trafficStatus, trafficMessage = m.used, m.count, m.updated, m.status, m.message
			scope = trafficScope(trafficStatus)
			if m.accountID > 0 {
				if cdtUsed, ok := s.getCachedCDTTraffic(g, m.accountID, cycle); ok {
					// The account list intentionally shows CDT's account/region
					// aggregate, while instance cards show CMS per-instance data.
					used = cdtUsed
					trafficStatus = "ok"
					trafficMessage = ""
					scope = "account"
				}
				billing = map[string]any{}
				if cached, ok := s.Store.GetSharedBillingCache(bssScope, "balance", "", 6*time.Hour); ok {
					billing["balance"] = cached["balance"]
					billing["currency"] = cached["currency"]
					if cached["error"] != nil {
						billing["error"] = cached["error"]
					}
				} else if cached, ok := s.Store.GetBillingCache(m.accountID, "balance", "", 6*time.Hour); ok {
					billing["balance"] = cached["balance"]
					billing["currency"] = cached["currency"]
					if cached["error"] != nil {
						billing["error"] = cached["error"]
					}
				}
				if cached, ok := s.Store.GetSharedBillingCache(bssScope, "bill_overview", cycle, 6*time.Hour); ok {
					attachMonthlyCost(billing, cached, g.SiteType)
					if billing["currency"] == nil || billing["currency"] == "" {
						billing["currency"] = cached["currency"]
					}
					if cached["error"] != nil {
						billing["error"] = cached["error"]
					}
				} else if cached, ok := s.Store.GetBillingCache(m.accountID, "bill_overview", cycle, 6*time.Hour); ok {
					attachMonthlyCost(billing, cached, g.SiteType)
					if billing["currency"] == nil || billing["currency"] == "" {
						billing["currency"] = cached["currency"]
					}
					if cached["error"] != nil {
						billing["error"] = cached["error"]
					}
				}
				if cached, ok := s.Store.GetBillingCache(m.accountID, "instance_bill", cycle, 6*time.Hour); ok && len(billing) == 0 {
					billing = cached
				}
				if len(billing) == 0 {
					billing = nil
				}
			}
		} else {
			if cached, ok := s.Store.GetSharedBillingCache(bssScope, "balance", "", 6*time.Hour); ok {
				billing = map[string]any{"balance": cached["balance"], "currency": cached["currency"]}
			}
			if cached, ok := s.Store.GetSharedBillingCache(bssScope, "bill_overview", cycle, 6*time.Hour); ok {
				if billing == nil {
					billing = map[string]any{}
				}
				attachMonthlyCost(billing, cached, g.SiteType)
				if billing["currency"] == nil || billing["currency"] == "" {
					billing["currency"] = cached["currency"]
				}
			}
		}
		if billing == nil {
			billing = map[string]any{"monthly_cost": nil, "balance": nil, "currency": map[bool]string{true: "USD", false: "CNY"}[app.NormalizeSiteType(g.SiteType) == "international"], "last_updated": nil}
		}
		billing["enabled"] = settings["enable_billing"] == "1"
		if billing["currency"] == nil || billing["currency"] == "" {
			billing["currency"] = map[bool]string{true: "USD", false: "CNY"}[app.NormalizeSiteType(g.SiteType) == "international"]
		}
		if billing["enabled"] == true && (billing["monthly_cost"] == nil || billing["balance"] == nil) {
			billing["error"] = "部分费用数据暂未获取或已过期，后台将自动重试"
		}
		usagePercent := 0.0
		if g.MaxTraffic > 0 {
			usagePercent = used / g.MaxTraffic * 100
		}
		usageLastUpdated := ""
		if updated > 0 {
			usageLastUpdated = time.Unix(updated, 0).Format("2006-01-02 15:04:05")
		}
		items = append(items, map[string]any{
			"rate": s.fx(), "ownerKey": g.Owner, "AccessKeyId": g.AccessKeyID, "AccessKeySecret": "********", "AccessKeySecretSet": g.AccessKeySecret != "",
			"regionId": g.RegionID, "maxTraffic": g.MaxTraffic, "remark": g.Remark, "colorTag": g.ColorTag, "note": g.Note, "siteType": g.SiteType, "groupKey": g.GroupKey,
			"windows": g.Windows, "poolAlias": g.PoolAlias, "scheduleEnabled": g.ScheduleEnabled, "scheduleMode": fallback(g.ScheduleMode, "daily"),
			"scheduleStartEnabled": g.ScheduleStartEnabled, "scheduleStopEnabled": g.ScheduleStopEnabled,
			"startTime": g.StartTime, "stopTime": g.StopTime, "scheduleWeekdays": g.ScheduleWeekdays,
			"startCron": g.StartCron, "stopCron": g.StopCron, "scheduleBlockedByTraffic": g.ScheduleBlockedByTraffic,
			"balanceAlertThreshold": g.BalanceAlertThreshold, "monthlyBudgetLimit": g.MonthlyBudgetLimit,
			"budgetAction": fallback(g.BudgetAction, "notify_only"), "budgetExtrapolate": g.BudgetExtrapolate,
			"usageUsed": used, "usageRemaining": maxFloat(g.MaxTraffic-used, 0), "usagePercent": usagePercent,
			"instanceCount": count, "usageLastUpdated": usageLastUpdated,
			"trafficStatus": trafficStatus, "trafficMessage": trafficMessage, "trafficScope": scope, "billing": billing,
		})
	}
	probes, _ := s.Store.ListProbes()
	index := map[int64]app.TrafficProbe{}
	for _, pr := range probes {
		index[pr.AccountID] = pr
	}
	for _, p := range s.pools(groups, accounts, index, time.Now()) {
		for _, key := range p.Members {
			for _, raw := range items {
				item := raw.(map[string]any)
				if item["groupKey"] == key {
					item["shared"] = len(p.Members) > 1
					item["available"] = p.Available
					if p.Available {
						item["usageUsed"] = p.Used
						item["poolLimit"] = p.Max
						item["usagePercent"] = mapPercent(p.Used, p.Max)
						item["usageRemaining"] = p.Remaining
					}
				}
			}
		}
	}
	result["Accounts"] = items
	s.json(w, 200, result)
}

func (s *Server) getCachedCDTTraffic(group app.AccountGroup, accountID int64, cycle string) (float64, bool) {
	const cacheAge = 5 * time.Minute
	scope := group.PoolID()
	if scope != "" {
		if cached, ok := s.Store.GetSharedBillingCache(scope, "cdt_traffic", cycle, cacheAge); ok {
			return numberFloat(cached["traffic"]), true
		}
	}
	if cached, ok := s.Store.GetBillingCache(accountID, "cdt_traffic", cycle, cacheAge); ok {
		return numberFloat(cached["traffic"]), true
	}
	client := s.Cloud
	if s.CloudFactory != nil {
		client = s.CloudFactory(app.Account{AccessKeyID: group.AccessKeyID, AccessKeySecret: group.AccessKeySecret, RegionID: group.RegionID, SiteType: group.SiteType})
	}
	if client == nil {
		return 0, false
	}
	traffic, err := client.GetTraffic(rctx(), group.RegionID)
	if err != nil {
		return 0, false
	}
	if scope != "" {
		_ = s.Store.SetSharedBillingCache(scope, "cdt_traffic", cycle, map[string]any{"traffic": traffic})
	}
	_ = s.Store.SetBillingCache(accountID, "cdt_traffic", cycle, map[string]any{"traffic": traffic})
	return traffic, true
}

func (s *Server) billDetails(w http.ResponseWriter, r *http.Request, data map[string]any) {
	const billingDetailCacheType = "bill_details_v8"
	if s.Store.GetSetting("enable_billing", "0") != "1" {
		s.error(w, http.StatusBadRequest, "请先在系统设置中开启费用中心")
		return
	}
	groupKey := stringValue(data["group_key"])
	if groupKey == "" {
		s.error(w, http.StatusBadRequest, "缺少账号组")
		return
	}

	now := app.BillingNow(time.Now())
	cycle := stringValue(data["billing_cycle"])
	if _, err := time.Parse("2006-01", cycle); err != nil {
		cycle = now.Format("2006-01")
	}
	days := number(data["days"], 7)
	if days < 1 {
		days = 1
	}
	if days > 31 {
		days = 31
	}
	from := now.AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	to := now.Format("2006-01-02")
	dates := billingDates(from, to)

	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, http.StatusInternalServerError, "账号组读取失败")
		return
	}
	accounts, err := s.Store.LoadAccounts(false)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "账号读取失败")
		return
	}
	group := app.AccountGroup{GroupKey: groupKey}
	for _, candidate := range groups {
		if candidate.GroupKey == groupKey {
			group = candidate
			break
		}
	}
	groupAccounts := make([]app.Account, 0)
	for _, account := range accounts {
		if account.GroupKey == groupKey && account.InstanceID != "" {
			groupAccounts = append(groupAccounts, account)
		}
	}
	if len(groupAccounts) == 0 && group.AccessKeyID == "" {
		s.error(w, http.StatusNotFound, "账号组不存在或缺少查询账单的凭据")
		return
	}
	if group.AccessKeyID == "" && len(groupAccounts) > 0 {
		group.AccessKeyID = groupAccounts[0].AccessKeyID
		group.AccessKeySecret = groupAccounts[0].AccessKeySecret
		group.RegionID = groupAccounts[0].RegionID
		group.SiteType = groupAccounts[0].SiteType
	}

	client := s.Cloud
	if s.CloudFactory != nil {
		client = s.CloudFactory(app.Account{
			AccessKeyID:     group.AccessKeyID,
			AccessKeySecret: group.AccessKeySecret,
			RegionID:        group.RegionID,
			SiteType:        group.SiteType,
		})
	}
	detailClient, ok := client.(cloud.BillingDetailClient)
	if !ok {
		s.error(w, http.StatusServiceUnavailable, "当前云客户端不支持账单明细")
		return
	}

	items := make([]cloud.BillingDetail, 0)
	currency := "CNY"
	if app.NormalizeSiteType(group.SiteType) == "international" {
		currency = "USD"
	}
	lastUpdated := ""
	var cacheAccountID int64
	if len(groupAccounts) > 0 {
		cacheAccountID = groupAccounts[0].ID
	}
	scopeKey := app.BillingScopeKey(group.AccessKeyID, group.SiteType)
	for _, billDate := range dates {
		billCycle := billDate[:7]
		var details []cloud.BillingDetail
		cached, cacheOK := s.Store.GetSharedBillingCache(scopeKey, billingDetailCacheType, billDate, 6*time.Hour)
		if !cacheOK && cacheAccountID > 0 {
			cached, cacheOK = s.Store.GetBillingCache(cacheAccountID, billingDetailCacheType, billDate, 6*time.Hour)
		}
		if cacheOK {
			details, err = decodeBillingDetails(cached["items"])
			if err != nil {
				cacheOK = false
			}
		}
		if cacheOK {
			if cachedCurrency := stringValue(cached["currency"]); cachedCurrency != "" {
				currency = cachedCurrency
			}
			lastUpdated = laterTimestamp(lastUpdated, stringValue(cached["updated_at"]))
		} else {
			details, err = detailClient.GetBillingDetails(r.Context(), group.SiteType, billCycle, billDate)
			if err != nil {
				s.error(w, http.StatusBadRequest, "账单明细查询失败: "+err.Error())
				return
			}
			if len(details) > 0 && details[0].Currency != "" {
				currency = details[0].Currency
			}
			updatedAt := app.BillingNow(time.Now()).Format("2006-01-02 15:04:05")
			cachePayload := map[string]any{
				"items":      details,
				"currency":   currency,
				"updated_at": updatedAt,
			}
			_ = s.Store.SetSharedBillingCache(scopeKey, billingDetailCacheType, billDate, cachePayload)
			if cacheAccountID > 0 {
				_ = s.Store.SetBillingCache(cacheAccountID, billingDetailCacheType, billDate, cachePayload)
			}
			lastUpdated = laterTimestamp(lastUpdated, updatedAt)
		}
		if len(details) > 0 && s.Store.GetSetting("cost_history", "0") != "1" && s.Store.GetSetting("cost_alerts", "0") != "1" {
			owner := s.Store.Owner(group.AccessKeyID)
			if owner == "" {
				owner = store.Fingerprint("key:" + group.AccessKeyID)
			}
			if saveErr := s.helperWorker().ArchiveCostDay(r.Context(), billDate, owner, details); saveErr != nil {
				s.Store.AddLog("warning", "账单明细归档失败："+app.RedactLogMessage(saveErr.Error()))
			}
		}
		for _, detail := range details {
			if detail.Date == "" || (detail.Date >= from && detail.Date <= to) {
				items = append(items, detail)
			}
		}
	}
	if len(items) > 0 {
		if resourceClient, ok := client.(cloud.BillingResourceClient); ok {
			instanceIDs := make([]string, 0, len(groupAccounts))
			for _, account := range groupAccounts {
				instanceIDs = append(instanceIDs, account.InstanceID)
			}
			resources, resourceErr := resourceClient.DescribeBillingResources(r.Context(), group.RegionID, instanceIDs)
			if resourceErr != nil && s.Log != nil {
				s.Log.Printf("费用中心当前资源补充失败: %v", resourceErr)
			}
			enrichBillingDetails(items, resources)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Date == items[j].Date {
			return items[i].ProductName < items[j].ProductName
		}
		return items[i].Date > items[j].Date
	})
	total := 0.0
	for _, item := range items {
		total += item.Amount
		if item.Currency != "" {
			currency = item.Currency
		}
	}
	s.json(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"billing_cycle": cycle,
			"from":          from,
			"to":            to,
			"days":          days,
			"currency":      currency,
			"total":         total,
			"items":         items,
			"last_updated":  lastUpdated,
		},
	})
}

func billingDates(from, to string) []string {
	start, startErr := time.ParseInLocation("2006-01-02", from, app.BeijingLocation)
	end, endErr := time.ParseInLocation("2006-01-02", to, app.BeijingLocation)
	if startErr != nil || endErr != nil || start.After(end) {
		return nil
	}
	dates := make([]string, 0, int(end.Sub(start).Hours()/24)+1)
	for current := start; !current.After(end); current = current.AddDate(0, 0, 1) {
		dates = append(dates, current.Format("2006-01-02"))
	}
	return dates
}

func decodeBillingDetails(value any) ([]cloud.BillingDetail, error) {
	if value == nil {
		return []cloud.BillingDetail{}, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var details []cloud.BillingDetail
	if err := json.Unmarshal(raw, &details); err != nil {
		return nil, err
	}
	return details, nil
}

func enrichBillingDetails(items []cloud.BillingDetail, resources map[string]cloud.BillingResource) {
	for index := range items {
		resourceID := strings.TrimSpace(items[index].InstanceID)
		resource, ok := resources[resourceID]
		if !ok {
			// Billing IDs can append region and charging attributes to an EIP ID.
			// Match only an already fetched resource; never alter the bill's ID.
			if baseID, _, hasAttributes := strings.Cut(resourceID, ";"); hasAttributes {
				resource, ok = resources[strings.TrimSpace(baseID)]
			}
		}
		if !ok {
			continue
		}
		resourceCopy := resource
		items[index].CurrentResource = &resourceCopy
	}
}

func laterTimestamp(current, candidate string) string {
	if current == "" || candidate > current {
		return candidate
	}
	return current
}

func (s *Server) status(w http.ResponseWriter) {
	s.writeStatus(w, false)
}

func (s *Server) writeStatus(w http.ResponseWriter, external bool) {
	accounts, _ := s.Store.LoadAccounts(false)
	groups, _ := s.Store.LoadGroups()
	groupByKey := make(map[string]app.AccountGroup, len(groups))
	groupByAKRegion := make(map[string]app.AccountGroup, len(groups))
	for _, g := range groups {
		if g.GroupKey != "" {
			groupByKey[g.GroupKey] = g
		}
		if g.AccessKeyID != "" && g.RegionID != "" {
			groupByAKRegion[g.AccessKeyID+"|"+strings.ToLower(g.RegionID)] = g
		}
	}
	probes, _ := s.Store.ListProbes()
	probeByAcc := make(map[int64]app.TrafficProbe, len(probes))
	for _, p := range probes {
		probeByAcc[p.AccountID] = p
	}
	rotGroups, _ := s.Store.ListRotationGroups()
	keepalives, _ := s.Store.ListKeepalives()
	owners := app.ComputeInstanceOwners(accounts, rotGroups, keepalives, s.Store.GetSetting("keep_alive", "0") == "1")
	eipTasks, _ := s.Store.ListActiveOrKeptEIPReplacements()
	dnsRecords, _ := s.Store.ListDNSRecords()

	domainsByAcc := map[int64][]string{}
	addAccDomain := func(accID int64, domain string) {
		domain = strings.TrimSpace(domain)
		if accID <= 0 || domain == "" {
			return
		}
		for _, cur := range domainsByAcc[accID] {
			if strings.EqualFold(cur, domain) {
				return
			}
		}
		domainsByAcc[accID] = append(domainsByAcc[accID], domain)
	}
	for _, rec := range dnsRecords {
		if rec.TargetKind == "account" && rec.TargetID > 0 {
			addAccDomain(rec.TargetID, rec.Record)
		}
	}
	for _, g := range rotGroups {
		if g.Enabled && g.ActiveAccountID > 0 {
			for _, dom := range g.BoundDomains {
				addAccDomain(g.ActiveAccountID, dom)
			}
		}
	}

	threshold := float64(numberString(s.Store.GetSetting("traffic_threshold", ""), 95))
	now := time.Now()
	data := make([]map[string]any, 0, len(accounts))
	for _, a := range accounts {
		if a.InstanceID == "" {
			continue
		}
		acctCycle := app.BillingCycleKey(now, a.TrafficResetDay)
		effectiveUsed := a.TrafficUsed
		effectiveSource := "none"
		if a.TrafficAPIStatus == "fallback_cdt" && (a.TrafficBillingMonth == acctCycle || a.TrafficBillingMonth == "") {
			effectiveSource = "cdt"
		} else if (a.TrafficAPIStatus == "ok" || (a.TrafficAPIStatus == "" && a.TrafficUsed > 0)) && (a.TrafficBillingMonth == acctCycle || a.TrafficBillingMonth == "") {
			effectiveSource = "cms"
		}
		var probeInfo any
		if p, ok := probeByAcc[a.ID]; ok && p.Enabled {
			poolLimit := s.Store.PoolLimit(a)
			apiAvail := a.TrafficAPIStatus == "ok" && (a.TrafficBillingMonth == acctCycle || a.TrafficBillingMonth == "")
			sameMonthStamp := p.LastReportAt > 0 && app.BillingCycleKey(time.Unix(p.LastReportAt, 0), a.TrafficResetDay) == acctCycle
			guardOK := worker.ProbeGuardValid(p.EffectiveGB, a.TrafficUsed, poolLimit, apiAvail)
			probeInfo = map[string]any{
				"online":         p.Online && sameMonthStamp,
				"netMode":        p.NetMode,
				"effectiveGb":    p.EffectiveGB,
				"lastRateBps":    p.LastRateBps,
				"iface":          p.InterfaceName,
				"source":         p.Source,
				"lastReportAt":   p.LastReportAt,
				"outlierIgnored": !guardOK,
				"cpuPct":         p.CPUPct,
				"memPct":         p.MemPct,
				"diskPct":        p.DiskPct,
				"load1":          p.Load1,
				"uptimeSec":      p.UptimeSec,
			}
			if p.Online && sameMonthStamp && p.BillingMonth == acctCycle && guardOK && p.EffectiveGB > effectiveUsed {
				effectiveUsed = p.EffectiveGB
				effectiveSource = "probe"
			} else if p.Online && sameMonthStamp && p.BillingMonth == acctCycle && guardOK && effectiveSource == "none" {
				effectiveUsed = p.EffectiveGB
				effectiveSource = "probe"
			}
		}
		throttledOrig := 0
		throttledTo := 0
		var throttledAt int64
		if tr := worker.ReadThrottleRecord(s.Store, a.ID); tr != nil && tr.OrigBandwidth > 0 {
			throttledOrig = tr.OrigBandwidth
			throttledTo = tr.ThrottledTo
			throttledAt = tr.At
		}
		percent := 0.0
		if a.MaxTraffic > 0 {
			percent = effectiveUsed / a.MaxTraffic * 100
		}
		attempt, _ := s.Store.TrafficStop(a, now)
		if attempt.FirstAt > 0 && now.Unix()-attempt.FirstAt >= 90 {
			attempt.Phase = "overdue"
		}
		grp, hasGrp := groupByKey[a.GroupKey]
		if !hasGrp && a.AccessKeyID != "" && a.RegionID != "" {
			grp = groupByAKRegion[a.AccessKeyID+"|"+strings.ToLower(a.RegionID)]
		}
		accRemark := strings.TrimSpace(grp.Remark)
		if accRemark == "" {
			accRemark = strings.TrimSpace(a.Remark)
		}
		if accRemark == "" {
			accRemark = maskKey(a.AccessKeyID)
		}
		customTags := app.SplitTags(a.CustomTags)
		if customTags == nil {
			customTags = []string{}
		}
		label := accRemark
		owner := owners[a.ID]
		var kaInfo any
		if ka, ok := keepalives[a.ID]; ok {
			if owner.Kind != "keepalive" && owner.Kind != "free" && owner.GroupEnabled {
				ka.YieldedTo = owner.Label + " · " + owner.GroupName
			}
			kaInfo = ka
		}
		var eipInfo any
		if t, ok := eipTasks[a.ID]; ok {
			eipInfo = t
		}
		domains := domainsByAcc[a.ID]
		if domains == nil {
			domains = []string{}
		}
		resetDay := a.TrafficResetDay
		if resetDay < 1 || resetDay > 28 {
			resetDay = 1
		}
		groupKey := a.GroupKey
		if external {
			groupKey = externalGroupKey(groupKey)
		}
		data = append(data, map[string]any{
			"trafficStop": attempt.Phase,
			"id":          a.ID, "accountId": a.ID, "instanceId": a.InstanceID, "instanceName": a.InstanceName,
			"customName": a.CustomName, "displayName": a.DisplayName(), "customTags": customTags, "customNote": a.CustomNote, "colorTag": a.ColorTag,
			"siteType": app.NormalizeSiteType(a.SiteType), "accountRemark": accRemark, "accountColor": grp.ColorTag, "accountAkTail": akTail(a.AccessKeyID),
			"instanceType": a.InstanceType, "instanceChargeType": a.InstanceChargeType,
			"expiredTime": a.ExpiredTime, "autoReleaseTime": a.AutoReleaseTime, "deletionProtection": a.DeletionProtection,
			"spotStrategy": a.SpotStrategy, "spotPriceLimit": a.SpotPriceLimit,
			"cpu": a.CPU, "memory": a.Memory, "osName": a.OSName,
			"region": a.RegionID, "regionId": a.RegionID, "regionName": a.RegionID, "zoneId": a.ZoneID,
			"status": a.InstanceStatus, "instanceStatus": a.InstanceStatus,
			"stoppedMode": a.StoppedMode, "preferredStopMode": a.PreferredStopMode, "sortOrder": a.SortOrder,
			"keepChargingWarning": a.InstanceStatus == "Stopped" && a.StoppedMode == "KeepCharging",
			"owner":               owner, "keepalive": kaInfo, "eipTask": eipInfo, "boundDomains": domains,
			"publicIp": a.PublicIP, "publicIpv6": a.PublicIPv6, "privateIp": a.PrivateIP,
			"internetChargeType": a.InternetChargeType, "trafficResetDay": resetDay, "bandwidthLimit": cloud.BandwidthLimit(a),
			"bwScheduleEnabled": a.BwScheduleEnabled, "bwScheduleLowStart": a.BwScheduleLowStart, "bwScheduleLowEnd": a.BwScheduleLowEnd,
			"bwScheduleLowMbps": a.BwScheduleLowMbps, "bwScheduleNormalMbps": a.BwScheduleNormalMbps, "bwScheduleActive": a.BwScheduleActive,
			"vpcId": a.VPCID, "vswitchId": a.VSwitchID, "securityGroupId": a.SecurityGroupID,
			"trafficUsed": a.TrafficUsed, "cmsTrafficUsed": a.TrafficUsed, "effectiveTrafficUsed": effectiveUsed, "effectiveTrafficSource": effectiveSource,
			"throttledOrigBandwidth": throttledOrig, "throttledTo": throttledTo, "throttledAt": throttledAt,
			"flow_used": a.TrafficUsed, "flow_total": a.MaxTraffic,
			"percentageOfUse": percent, "rate95": percent >= threshold, "maxTraffic": a.MaxTraffic,
			"remark": a.Remark, "accountLabel": label + " / " + a.RegionID, "groupKey": groupKey,
			"protectionSuspended": a.ProtectionSuspended, "protectionReason": a.ProtectionSuspendReason, "healthStatus": a.HealthStatus, "trafficStatus": a.TrafficAPIStatus, "trafficMessage": a.TrafficAPIMessage,
			"trafficScope": trafficScope(a.TrafficAPIStatus), "internetMaxBandwidthOut": a.InternetBandwidth,
			"publicIpMode": a.PublicIPMode, "eipAllocationId": a.EIPAllocationID, "eipAddress": a.EIPAddress, "eipManaged": a.EIPManaged,
			"softBreakerState": a.SoftBreakerState, "egressSummary": worker.EgressSummary(a), "scheduleBlockedByTraffic": a.ScheduleBlockedByTraffic,
			"simAction": s.Store.GetSetting(fmt.Sprint("preview_", a.ID), ""), "updatedAt": a.UpdatedAt, "probe": probeInfo, "sample": s.Store.Observation(a.ID), "pausedUntil": s.Store.PauseUntil(a.ID), "manualStop": a.AutoStartBlocked,
			"cloudPresence": a.CloudPresence, "missingSince": a.MissingSince,
			"operationLocked": a.IsDeleted == 1 || a.CloudPresence == "missing" || a.InstanceStatus == "Releasing" || s.Store.AccountHasCriticalEIPSwitch(a.ID),
		})
	}
	s.json(w, 200, map[string]any{"data": data, "system_last_run": s.Store.LastRun(), "sync_interval": numberString(s.Store.GetSetting("api_interval", ""), 600), "sensitive_visible": true})
}

func trafficScope(status string) string {
	if status == "fallback_cdt" {
		return "account"
	}
	return "instance"
}

var publicURLPathRe = regexp.MustCompile(`^[A-Za-z0-9._~/-]*$`)

func validatePublicURL(raw string) (string, error) {
	pub := strings.TrimSpace(raw)
	if pub == "" {
		return "", nil
	}
	if strings.ContainsAny(pub, " \t\r\n'\"`\\?;#") {
		return "", fmt.Errorf("对外访问地址格式无效（示例：https://ecs.example.com）")
	}
	parsed, err := url.Parse(pub)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !app.ValidHostHeader(parsed.Host) || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.ForceQuery {
		return "", fmt.Errorf("对外访问地址格式无效（示例：https://ecs.example.com）")
	}
	if parsed.Path != "" {
		if strings.Contains(parsed.Path, "..") || !publicURLPathRe.MatchString(parsed.Path) {
			return "", fmt.Errorf("对外访问地址路径格式无效")
		}
		cleaned := path.Clean(parsed.Path)
		if cleaned == "." || cleaned == "/" {
			cleaned = ""
		}
		parsed.Path = strings.TrimRight(cleaned, "/")
	}
	parsed.RawPath = ""
	return strings.TrimRight(parsed.String(), "/"), nil
}

func normalizeBarkURL(raw string) string {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if u == "" || u == "<nil>" {
		return "https://api.day.app"
	}
	return u
}

func normalizeTelegramProxyType(raw string) string {
	t := strings.ToLower(strings.TrimSpace(raw))
	switch t {
	case "", "<nil>", "none":
		return "none"
	case "custom", "url":
		return "url"
	default:
		return t
	}
}

func normalizeSMTPSecure(raw string, port int) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "<nil>" {
		if port <= 0 || port == 465 {
			return "ssl"
		}
		return "tls"
	}
	return s
}

func keepsStoredSecret(m map[string]any, field, savedEncrypted string) bool {
	if savedEncrypted == "" {
		return false
	}
	if m == nil {
		return true
	}
	raw, present := m[field]
	if !present {
		return true
	}
	return stringValue(raw) == "********"
}

func validServerRegionID(region string) bool {
	region = strings.TrimSpace(region)
	if len(region) == 1 && region[0] >= 'a' && region[0] <= 'z' {
		return true
	}
	return app.ValidRegionID(region)
}

func maskKey(key string) string {
	key = strings.TrimSpace(key)
	if len(key) > 8 {
		return key[:4] + "****" + key[len(key)-4:]
	}
	if len(key) > 2 {
		return key[:2] + "****"
	}
	if key != "" {
		return "****"
	}
	return ""
}

func (s *Server) validateNotifications(data map[string]any) error {
	notifyMap, ok := data["Notification"].(map[string]any)
	if !ok {
		return nil
	}
	saved := s.Store.Settings()

	savedHost := strings.TrimSpace(fallback(saved["notify_host"], ""))
	savedPort := numberString(saved["notify_port"], 465)
	savedUser := strings.TrimSpace(fallback(saved["notify_username"], ""))
	savedSecure := normalizeSMTPSecure(saved["notify_secure"], savedPort)
	inHost := savedHost
	if _, has := notifyMap["host"]; has {
		inHost = strings.TrimSpace(stringValue(notifyMap["host"]))
	}
	inPort := savedPort
	if _, has := notifyMap["port"]; has {
		inPort = number(notifyMap["port"], 465)
	}
	inUser := savedUser
	if _, has := notifyMap["username"]; has {
		inUser = strings.TrimSpace(stringValue(notifyMap["username"]))
	}
	inSecure := savedSecure
	if _, has := notifyMap["secure"]; has {
		inSecure = normalizeSMTPSecure(stringValue(notifyMap["secure"]), inPort)
	}
	if keepsStoredSecret(notifyMap, "password", saved["notify_password"]) &&
		(inHost != savedHost || inPort != savedPort || inUser != savedUser || inSecure != savedSecure) {
		return fmt.Errorf("修改 SMTP 服务器或账号后，请重新输入邮箱密码")
	}

	if tg, hasTG := notifyMap["telegram"].(map[string]any); hasTG {
		savedType := normalizeTelegramProxyType(saved["notify_tg_proxy_type"])
		savedURL := strings.TrimSpace(fallback(saved["notify_tg_proxy_url"], ""))
		savedIP := strings.TrimSpace(fallback(saved["notify_tg_proxy_ip"], ""))
		savedTGPort := strings.TrimSpace(fallback(saved["notify_tg_proxy_port"], ""))
		savedTGUser := strings.TrimSpace(fallback(saved["notify_tg_proxy_user"], ""))

		inType := savedType
		if _, has := tg["proxy_type"]; has {
			inType = normalizeTelegramProxyType(stringValue(tg["proxy_type"]))
		}
		inURL := savedURL
		if _, has := tg["proxy_url"]; has {
			inURL = strings.TrimSpace(stringValue(tg["proxy_url"]))
		}
		inIP := savedIP
		if _, has := tg["proxy_ip"]; has {
			inIP = strings.TrimSpace(stringValue(tg["proxy_ip"]))
		}
		inTGPort := savedTGPort
		if _, has := tg["proxy_port"]; has {
			inTGPort = strings.TrimSpace(stringValue(tg["proxy_port"]))
		}
		inTGUser := savedTGUser
		if _, has := tg["proxy_user"]; has {
			inTGUser = strings.TrimSpace(stringValue(tg["proxy_user"]))
		}
		if inType == "url" && inURL != "" {
			if _, err := app.ValidateOutboundURL(inURL, true); err != nil {
				return fmt.Errorf("Telegram 反代地址无效: %w", err)
			}
		}
		if (keepsStoredSecret(tg, "token", saved["notify_tg_token"]) || keepsStoredSecret(tg, "proxy_pass", saved["notify_tg_proxy_pass"])) &&
			(inType != savedType || inURL != savedURL || inIP != savedIP || inTGPort != savedTGPort || inTGUser != savedTGUser) {
			return fmt.Errorf("修改 Telegram 代理设置后，请重新输入完整的 Bot Token / 代理密码")
		}
	}

	if wh, hasWH := notifyMap["webhook"].(map[string]any); hasWH {
		savedURL := strings.TrimSpace(fallback(saved["notify_wh_url"], ""))
		inURL := savedURL
		if _, has := wh["url"]; has {
			inURL = strings.TrimSpace(stringValue(wh["url"]))
		}
		if inURL != "" {
			if _, err := app.ValidateOutboundURL(inURL, true); err != nil {
				return fmt.Errorf("Webhook 地址无效: %w", err)
			}
		}
		if keepsStoredSecret(wh, "headers", saved["notify_wh_headers"]) && inURL != savedURL {
			return fmt.Errorf("修改 Webhook 地址后，请重新输入自定义请求头密钥")
		}
	}

	if bark, hasBark := notifyMap["bark"].(map[string]any); hasBark {
		savedURL := normalizeBarkURL(saved["notify_bark_url"])
		savedBasicUser := strings.TrimSpace(fallback(saved["notify_bark_basic_user"], ""))
		inURL := savedURL
		_, hasU := bark["url"]
		_, hasE := bark["endpoint"]
		if hasU || hasE {
			inURL = normalizeBarkURL(fallback(strings.TrimSpace(stringValue(bark["url"])), strings.TrimSpace(stringValue(bark["endpoint"]))))
		}
		if _, err := app.ValidateOutboundURL(inURL, true); err != nil {
			return fmt.Errorf("Bark 服务地址无效: %w", err)
		}
		inBasicUser := savedBasicUser
		if _, has := bark["basic_user"]; has {
			inBasicUser = strings.TrimSpace(stringValue(bark["basic_user"]))
		}
		if (keepsStoredSecret(bark, "device_key", saved["notify_bark_device_key"]) || keepsStoredSecret(bark, "basic_pass", saved["notify_bark_basic_pass"])) &&
			(inURL != savedURL || inBasicUser != savedBasicUser) {
			return fmt.Errorf("修改 Bark 服务地址或认证账号后，请重新输入完整的密钥/密码")
		}
	}
	return nil
}

func (s *Server) saveConfig(data map[string]any) error {
	return s.saveConfigWithSession(data, "")
}

func (s *Server) saveConfigWithSession(data map[string]any, currentSessionID string) error {
	if len(data) == 1 {
		if _, ok := data["Accounts"]; ok {
			_, err := s.saveAccounts(data)
			return err
		}
	}
	if raw, ok := data["Accounts"].([]any); ok {
		if err := validateAccountRegionUniqueness(raw); err != nil {
			return err
		}
	}
	brandName := "ECS 控制台"
	if brand, ok := data["AppBrand"].(map[string]any); ok {
		brandName = strings.TrimSpace(stringValue(brand["name"]))
		if brandName == "" {
			brandName = "ECS 控制台"
		}
		if len([]rune(brandName)) > 40 {
			return fmt.Errorf("控制台名称不能超过 40 个字符")
		}
	}
	threshold := number(data["traffic_threshold"], 95)
	if threshold < 1 || threshold > 100 {
		return fmt.Errorf("流量阈值必须在 1 到 100 之间")
	}
	switch stringValue(data["threshold_action"]) {
	case "", "stop_and_notify", "notify_only", "unbind_eip_and_notify", "block_sg_and_notify":
	default:
		return fmt.Errorf("流量保护策略无效")
	}
	switch stringValue(data["shutdown_mode"]) {
	case "", "StopCharging", "KeepCharging":
	default:
		return fmt.Errorf("停机模式无效")
	}
	interval := number(data["api_interval"], 600)
	if interval < 30 || interval > 86400 {
		return fmt.Errorf("API 间隔必须在 30 到 86400 秒之间")
	}
	if _, hasOffset := data["reconcile_offset"]; hasOffset {
		off := number(data["reconcile_offset"], -1)
		if off < 0 || off > 59 {
			return fmt.Errorf("巡检起始偏移秒必须在 0 到 59 之间")
		}
	}
	var normalizedPublicURL string
	hasPublicURL := false
	if rawPub, hasPub := data["public_url"]; hasPub {
		cleanPub, pubErr := validatePublicURL(stringValue(rawPub))
		if pubErr != nil {
			return pubErr
		}
		normalizedPublicURL = cleanPub
		hasPublicURL = true
	}
	wasPasswordLoginEnabled := settingBool(s.Store.GetSetting("password_login_enabled", ""), true)
	passwordLoginEnabled := wasPasswordLoginEnabled
	if _, exists := data["password_login_enabled"]; exists {
		passwordLoginEnabled = truthy(data["password_login_enabled"])
	}
	if !passwordLoginEnabled && s.Store.PasskeyCount() == 0 {
		return fmt.Errorf("关闭密码登录前请先设置至少一个 Passkey")
	}
	if brand, ok := data["AppBrand"].(map[string]any); ok && !validBrandLogoURL(stringValue(brand["logo_url"])) {
		return fmt.Errorf("Logo 地址无效")
	}
	warnings := s.Store.GetSetting("traffic_warnings", "")
	if v, ok := data["traffic_warnings"]; ok {
		warnings = stringValue(v)
	}
	if _, err := worker.WarningLevels(warnings, float64(threshold)); err != nil {
		return err
	}
	if err := s.validateIntegrations(data); err != nil {
		return err
	}
	if err := s.validateNotifications(data); err != nil {
		return err
	}
	if _, hasAccounts := data["Accounts"]; hasAccounts {
		if _, _, err := s.parseAndValidateAccounts(data); err != nil {
			return err
		}
	}
	updates := map[string]string{}
	for key, value := range map[string]any{"traffic_warnings": warnings, "traffic_threshold": threshold, "shutdown_mode": fallback(stringValue(data["shutdown_mode"]), "KeepCharging"), "force_stop": bool01(data["force_stop"]), "threshold_action": fallback(stringValue(data["threshold_action"]), "stop_and_notify"), "keep_alive": bool01(data["keep_alive"]), "monthly_auto_start": bool01(data["monthly_auto_start"]), "api_interval": interval, "enable_billing": bool01(data["enable_billing"]), "password_login_enabled": bool01(passwordLoginEnabled)} {
		updates[key] = fmt.Sprint(value)
	}
	if _, hasOffset := data["reconcile_offset"]; hasOffset {
		updates["reconcile_offset"] = strconv.Itoa(number(data["reconcile_offset"], 0))
	}
	if hasPublicURL {
		updates["public_url"] = normalizedPublicURL
	}
	if _, ok := data["auto_orphan_audit"]; ok {
		updates["auto_orphan_audit"] = bool01(data["auto_orphan_audit"])
	}
	_, hasThrottleEnabled := data["auto_throttle_enabled"]
	_, hasThrottlePct := data["auto_throttle_percent"]
	_, hasThrottleMbps := data["auto_throttle_mbps"]
	if hasThrottleEnabled || hasThrottlePct || hasThrottleMbps {
		enabled := settingBool(s.Store.GetSetting("auto_throttle_enabled", ""), false)
		if hasThrottleEnabled {
			enabled = truthy(data["auto_throttle_enabled"])
		}
		trigPct := number(data["auto_throttle_percent"], numberString(s.Store.GetSetting("auto_throttle_percent", ""), 85))
		mbps := number(data["auto_throttle_mbps"], numberString(s.Store.GetSetting("auto_throttle_mbps", ""), 50))
		if enabled && (trigPct < 1 || trigPct >= threshold) {
			return fmt.Errorf("自动限速触发比例必须在 1%% 至熔断阈值 (%d%%) 以下", threshold)
		}
		if mbps < 1 || mbps > 200 {
			return fmt.Errorf("自动限速目标带宽必须在 1 到 200 Mbps 之间")
		}
		updates["auto_throttle_enabled"] = bool01(enabled)
		updates["auto_throttle_percent"] = strconv.Itoa(trigPct)
		updates["auto_throttle_mbps"] = strconv.Itoa(mbps)
	}
	if _, ok := data["probe_offline_seconds"]; ok {
		sec := number(data["probe_offline_seconds"], 600)
		if sec < 0 {
			sec = 0
		} else if sec > 0 && sec < 300 {
			sec = 300
		}
		updates["probe_offline_seconds"] = strconv.Itoa(sec)
	}
	if _, ok := data["alert_dedup_seconds"]; ok {
		sec := number(data["alert_dedup_seconds"], 120)
		if sec < 0 {
			sec = 0
		} else if sec > 3600 {
			sec = 3600
		}
		updates["alert_dedup_seconds"] = strconv.Itoa(sec)
	}
	if _, ok := data["alert_storm_threshold"]; ok {
		th := number(data["alert_storm_threshold"], 3)
		if th < 0 {
			th = 0
		} else if th > 20 {
			th = 20
		}
		updates["alert_storm_threshold"] = strconv.Itoa(th)
	}
	if _, ok := data["cloud_assistant_enabled"]; ok {
		updates["cloud_assistant_enabled"] = bool01(data["cloud_assistant_enabled"])
	}
	if _, ok := data["eip_verify_port"]; ok {
		pt := number(data["eip_verify_port"], 0)
		if pt < 0 || pt > 65535 {
			pt = 0
		}
		updates["eip_verify_port"] = strconv.Itoa(pt)
	}
	if _, ok := data["eip_verify_proto"]; ok {
		proto := strings.ToLower(strings.TrimSpace(stringValue(data["eip_verify_proto"])))
		if proto != "tcp" && proto != "http" && proto != "https" {
			proto = "tcp"
		}
		updates["eip_verify_proto"] = proto
	}
	if _, ok := data["bill_spike_pct"]; ok {
		pct := number(data["bill_spike_pct"], 200)
		if pct < 120 {
			pct = 120
		} else if pct > 1000 {
			pct = 1000
		}
		updates["bill_spike_pct"] = strconv.Itoa(pct)
	}
	if brand, ok := data["AppBrand"].(map[string]any); ok {
		logoURL := strings.TrimSpace(stringValue(brand["logo_url"]))
		if !validBrandLogoURL(logoURL) {
			return fmt.Errorf("Logo 地址只允许使用站内路径或 https:// 链接")
		}
		updates["app_name"] = brandName
		updates["app_logo_url"] = logoURL
		if rawPreset, hasPreset := brand["logo_preset"]; hasPreset {
			updates["app_logo_preset"] = validLogoPreset(stringValue(rawPreset))
		}
	}
	passwordChanged := false
	if password := stringValue(data["admin_password"]); password != "" && password != "********" {
		hash, err := store.HashAdminPassword(password)
		if err != nil {
			return err
		}
		updates["admin_password"] = hash
		passwordChanged = true
	}
	revokeAuth := passwordChanged || (wasPasswordLoginEnabled && !passwordLoginEnabled)
	s.Store.ActionMu.Lock()
	settingsErr := s.Store.SaveConfigAtomic(updates, !passwordLoginEnabled, revokeAuth, currentSessionID)
	s.Store.ActionMu.Unlock()
	if settingsErr != nil {
		return settingsErr
	}
	if err := s.saveIntegrations(data); err != nil {
		return err
	}
	if ddns, ok := data["Ddns"].(map[string]any); ok {
		_ = s.Store.SetSetting("ddns_enabled", bool01(ddns["enabled"]))
		_ = s.Store.SetSetting("ddns_provider", stringValue(ddns["provider"]))
		_ = s.Store.SetSetting("ddns_domain", stringValue(ddns["domain"]))
		if cf, ok := ddns["cloudflare"].(map[string]any); ok {
			_ = s.Store.SetSetting("ddns_cf_zone_id", stringValue(cf["zone_id"]))
			_ = s.Store.SetSetting("ddns_cf_proxied", bool01(cf["proxied"]))
			if err := s.saveSecretField("ddns_cf_token", cf, "token"); err != nil {
				return err
			}
		}
	}
	if notify, ok := data["Notification"].(map[string]any); ok {
		saved := s.Store.Settings()
		smtpHost := strings.TrimSpace(fallback(saved["notify_host"], ""))
		if _, has := notify["host"]; has {
			smtpHost = strings.TrimSpace(stringValue(notify["host"]))
		}
		smtpPort := numberString(saved["notify_port"], 465)
		if _, has := notify["port"]; has {
			smtpPort = number(notify["port"], 465)
		}
		smtpUser := strings.TrimSpace(fallback(saved["notify_username"], ""))
		if _, has := notify["username"]; has {
			smtpUser = strings.TrimSpace(stringValue(notify["username"]))
		}
		smtpSecure := normalizeSMTPSecure(saved["notify_secure"], smtpPort)
		if _, has := notify["secure"]; has {
			smtpSecure = normalizeSMTPSecure(stringValue(notify["secure"]), smtpPort)
		}
		smtpEmail := strings.TrimSpace(fallback(saved["notify_email"], ""))
		if _, has := notify["email"]; has {
			smtpEmail = strings.TrimSpace(stringValue(notify["email"]))
		}
		emailEnabled := settingBool(saved["notify_email_enabled"], true)
		if _, has := notify["email_enabled"]; has {
			emailEnabled = truthy(notify["email_enabled"])
		}
		dailyEnabled := settingBool(saved["notify_daily_enabled"], false)
		if _, has := notify["daily_enabled"]; has {
			dailyEnabled = truthy(notify["daily_enabled"])
		}
		dailyTime := fallback(saved["notify_daily_time"], "00:00")
		if _, has := notify["daily_time"]; has {
			dailyTime = fallback(stringValue(notify["daily_time"]), "00:00")
		}
		for key, value := range map[string]any{"notify_email_enabled": bool01(emailEnabled), "notify_email": smtpEmail, "notify_host": smtpHost, "notify_port": smtpPort, "notify_username": smtpUser, "notify_secure": smtpSecure, "notify_daily_enabled": bool01(dailyEnabled), "notify_daily_time": dailyTime} {
			if err := s.Store.SetSetting(key, fmt.Sprint(value)); err != nil {
				return err
			}
		}
		if err := s.saveSecretField("notify_password", notify, "password"); err != nil {
			return err
		}
		if tg, ok := notify["telegram"].(map[string]any); ok {
			tgProxyType := normalizeTelegramProxyType(saved["notify_tg_proxy_type"])
			if _, has := tg["proxy_type"]; has {
				tgProxyType = normalizeTelegramProxyType(stringValue(tg["proxy_type"]))
			}
			tgProxyURL := strings.TrimSpace(fallback(saved["notify_tg_proxy_url"], ""))
			if _, has := tg["proxy_url"]; has {
				tgProxyURL = strings.TrimSpace(stringValue(tg["proxy_url"]))
			}
			tgProxyIP := strings.TrimSpace(fallback(saved["notify_tg_proxy_ip"], ""))
			if _, has := tg["proxy_ip"]; has {
				tgProxyIP = strings.TrimSpace(stringValue(tg["proxy_ip"]))
			}
			tgProxyPort := strings.TrimSpace(fallback(saved["notify_tg_proxy_port"], ""))
			if _, has := tg["proxy_port"]; has {
				tgProxyPort = strings.TrimSpace(stringValue(tg["proxy_port"]))
			}
			tgProxyUser := strings.TrimSpace(fallback(saved["notify_tg_proxy_user"], ""))
			if _, has := tg["proxy_user"]; has {
				tgProxyUser = strings.TrimSpace(stringValue(tg["proxy_user"]))
			}
			tgChatID := strings.TrimSpace(fallback(saved["notify_tg_chat_id"], ""))
			if _, has := tg["chat_id"]; has {
				tgChatID = strings.TrimSpace(stringValue(tg["chat_id"]))
			}
			tgAllowed := strings.TrimSpace(fallback(saved["notify_tg_allowed_user_ids"], ""))
			if _, has := tg["allowed_user_ids"]; has {
				tgAllowed = strings.TrimSpace(stringValue(tg["allowed_user_ids"]))
			}
			tgEnabled := settingBool(saved["notify_tg_enabled"], false)
			if _, has := tg["enabled"]; has {
				tgEnabled = truthy(tg["enabled"])
			}
			controlEnabled := settingBool(saved["notify_tg_control"], true)
			if v, has := tg["control"]; has {
				controlEnabled = truthy(v)
			}
			// Commit the endpoint and credentials together. A long poll must
			// never see a new proxy paired with yesterday's token.
			tgSettings := map[string]string{
				"notify_tg_enabled": bool01(tgEnabled), "notify_tg_control": bool01(controlEnabled), "notify_tg_chat_id": tgChatID,
				"notify_tg_proxy_type": tgProxyType, "notify_tg_proxy_url": tgProxyURL, "notify_tg_proxy_ip": tgProxyIP,
				"notify_tg_proxy_port": tgProxyPort, "notify_tg_proxy_user": tgProxyUser, "notify_tg_allowed_user_ids": tgAllowed,
				"notify_tg_confirm_ttl": strconv.Itoa(maxInt(number(tg["confirm_ttl"], numberString(saved["notify_tg_confirm_ttl"], 60)), 30)),
			}
			if tgEnabled && controlEnabled && (!settingBool(saved["notify_tg_enabled"], false) || !settingBool(saved["notify_tg_control"], true)) {
				tgSettings["notify_tg_control_since"] = strconv.FormatInt(time.Now().Unix(), 10)
			}
			for field, key := range map[string]string{"token": "notify_tg_token", "proxy_pass": "notify_tg_proxy_pass"} {
				if raw, has := tg[field]; has {
					text, ok := raw.(string)
					if !ok {
						return fmt.Errorf("密钥字段格式无效")
					}
					if text != "********" {
						sealed, err := s.Store.Seal(text)
						if err != nil {
							return err
						}
						tgSettings[key] = sealed
					}
				}
			}
			if err := s.Store.SetSettings(tgSettings); err != nil {
				return err
			}
		}
		if webhook, ok := notify["webhook"].(map[string]any); ok {
			whURL := strings.TrimSpace(fallback(saved["notify_wh_url"], ""))
			if _, has := webhook["url"]; has {
				whURL = strings.TrimSpace(stringValue(webhook["url"]))
			}
			whEnabled := settingBool(saved["notify_wh_enabled"], false)
			if _, has := webhook["enabled"]; has {
				whEnabled = truthy(webhook["enabled"])
			}
			whBody := saved["notify_wh_body"]
			if _, has := webhook["body"]; has {
				whBody = stringValue(webhook["body"])
			}
			for key, value := range map[string]any{"notify_wh_enabled": bool01(whEnabled), "notify_wh_preset": fallback(stringValue(webhook["preset"]), fallback(saved["notify_wh_preset"], "custom")), "notify_wh_url": whURL, "notify_wh_method": fallback(stringValue(webhook["method"]), fallback(saved["notify_wh_method"], "POST")), "notify_wh_request_type": fallback(stringValue(webhook["request_type"]), fallback(saved["notify_wh_request_type"], "JSON")), "notify_wh_body": whBody} {
				if err := s.Store.SetSetting(key, fmt.Sprint(value)); err != nil {
					return err
				}
			}
			if err := s.saveSecretField("notify_wh_headers", webhook, "headers"); err != nil {
				return err
			}
		}
		if bark, ok := notify["bark"].(map[string]any); ok {
			barkURL := normalizeBarkURL(saved["notify_bark_url"])
			_, hasU := bark["url"]
			_, hasE := bark["endpoint"]
			if hasU || hasE {
				barkURL = normalizeBarkURL(fallback(strings.TrimSpace(stringValue(bark["url"])), strings.TrimSpace(stringValue(bark["endpoint"]))))
			}
			barkBasicUser := strings.TrimSpace(fallback(saved["notify_bark_basic_user"], ""))
			if _, has := bark["basic_user"]; has {
				barkBasicUser = strings.TrimSpace(stringValue(bark["basic_user"]))
			}
			barkEnabled := settingBool(saved["notify_bark_enabled"], false)
			if _, has := bark["enabled"]; has {
				barkEnabled = truthy(bark["enabled"])
			}
			barkGroup := fallback(saved["notify_bark_group"], "ECS控制台")
			if _, has := bark["group"]; has {
				barkGroup = fallback(stringValue(bark["group"]), "ECS控制台")
			}
			barkSound := saved["notify_bark_sound"]
			if _, has := bark["sound"]; has {
				barkSound = stringValue(bark["sound"])
			}
			for key, value := range map[string]any{
				"notify_bark_enabled":    bool01(barkEnabled),
				"notify_bark_url":        barkURL,
				"notify_bark_group":      barkGroup,
				"notify_bark_sound":      barkSound,
				"notify_bark_basic_user": barkBasicUser,
			} {
				if err := s.Store.SetSetting(key, fmt.Sprint(value)); err != nil {
					return err
				}
			}
			if err := s.saveSecretField("notify_bark_device_key", bark, "device_key"); err != nil {
				return err
			}
			if err := s.saveSecretField("notify_bark_basic_pass", bark, "basic_pass"); err != nil {
				return err
			}
		}
	}
	if _, ok := data["Accounts"]; ok {
		_, err := s.saveAccounts(data)
		return err
	}

	return nil
}

type groupLabelPresence struct {
	hasColor bool
	hasNote  bool
}

func (s *Server) parseAndValidateAccounts(data map[string]any) ([]app.AccountGroup, []groupLabelPresence, error) {
	raw, ok := data["Accounts"].([]any)
	if !ok {
		return nil, nil, fmt.Errorf("账号列表格式无效")
	}
	if err := validateAccountRegionUniqueness(raw); err != nil {
		return nil, nil, err
	}
	oldGroups, _ := s.Store.LoadGroups()
	groups := make([]app.AccountGroup, 0, len(raw))
	labelPresence := make([]groupLabelPresence, 0, len(raw))
	for _, v := range raw {
		rawMap, _ := v.(map[string]any)
		b, _ := json.Marshal(v)
		var g app.AccountGroup
		if json.Unmarshal(b, &g) != nil || strings.TrimSpace(g.AccessKeyID) == "" || strings.TrimSpace(g.RegionID) == "" || !validServerRegionID(g.RegionID) {
			return nil, nil, fmt.Errorf("账号或地域格式无效，请检查输入")
		}
		g.AccessKeyID = strings.TrimSpace(g.AccessKeyID)
		g.RegionID = strings.TrimSpace(g.RegionID)
		var prevGroup *app.AccountGroup
		for i := range oldGroups {
			o := &oldGroups[i]
			if (g.GroupKey != "" && o.GroupKey == g.GroupKey) || (o.AccessKeyID == g.AccessKeyID && strings.EqualFold(o.RegionID, g.RegionID)) {
				prevGroup = o
				break
			}
		}
		var presence groupLabelPresence
		if rawMap != nil {
			_, presence.hasColor = rawMap["colorTag"]
			_, presence.hasNote = rawMap["note"]
			if prevGroup != nil {
				if !presence.hasColor {
					g.ColorTag = prevGroup.ColorTag
				}
				if !presence.hasNote {
					g.Note = prevGroup.Note
				}
			}
		}
		g.ColorTag = app.NormalizeColorTag(g.ColorTag)
		g.Note = app.TruncateRunes(g.Note, 200)
		if g.ScheduleEnabled && g.ScheduleMode == "windows" {
			if err := worker.ValidateWindows(g.Windows); err != nil {
				return nil, nil, err
			}
			g.ScheduleStartEnabled = true
			g.ScheduleStopEnabled = true
		}
		if g.AccessKeySecret == "********" {
			matched := false
			for _, o := range oldGroups {
				if o.GroupKey == g.GroupKey && o.AccessKeyID == g.AccessKeyID && strings.EqualFold(o.RegionID, g.RegionID) && o.AccessKeySecret != "" && o.AccessKeySecret != "********" {
					g.AccessKeySecret = o.AccessKeySecret
					matched = true
					break
				}
			}
			if !matched {
				return nil, nil, fmt.Errorf("修改 AccessKeyId 或地域后，请重新输入完整的 AccessKey Secret")
			}
		}
		if g.AccessKeyID != "" && g.RegionID != "" {
			if g.MaxTraffic <= 0 {
				g.MaxTraffic = app.DefaultLimit(g.RegionID)
			}
			if g.ScheduleEnabled && g.ScheduleMode == "cron" {
				if g.ScheduleStartEnabled && strings.TrimSpace(g.StartCron) != "" {
					if err := worker.ValidateCron(g.StartCron); err != nil {
						return nil, nil, fmt.Errorf("开机 Cron 无效: %w", err)
					}
				}
				if g.ScheduleStopEnabled && strings.TrimSpace(g.StopCron) != "" {
					if err := worker.ValidateCron(g.StopCron); err != nil {
						return nil, nil, fmt.Errorf("停机 Cron 无效: %w", err)
					}
				}
			}
			groups = append(groups, g)
			labelPresence = append(labelPresence, presence)
		}
	}
	return groups, labelPresence, nil
}

func (s *Server) saveAccounts(data map[string]any) ([]string, error) {
	var warnings []string
	groups, labelPresence, err := s.parseAndValidateAccounts(data)
	if err != nil {
		return warnings, err
	}
	{
		// Update the pool membership and quotas under the same lock used by
		// automation. Release it before any inventory/network operation.
		err := func() error {
			s.Store.ActionMu.Lock()
			defer s.Store.ActionMu.Unlock()
			if freshOldGroups, loadErr := s.Store.LoadGroups(); loadErr == nil {
				for i := range groups {
					fp := labelPresence[i]
					if fp.hasColor && fp.hasNote {
						continue
					}
					for j := range freshOldGroups {
						o := &freshOldGroups[j]
						if (groups[i].GroupKey != "" && o.GroupKey == groups[i].GroupKey) ||
							(o.AccessKeyID == groups[i].AccessKeyID && strings.EqualFold(o.RegionID, groups[i].RegionID)) {
							if !fp.hasColor {
								groups[i].ColorTag = app.NormalizeColorTag(o.ColorTag)
							}
							if !fp.hasNote {
								groups[i].Note = app.TruncateRunes(o.Note, 200)
							}
							break
						}
					}
				}
			}
			var err error
			if err := s.Store.SaveGroups(groups); err != nil {
				return err
			}
			// SaveGroups fills in derived keys and persists encrypted secrets on a
			// copy, so reload the canonical groups before applying or syncing them.
			groups, err = s.Store.LoadGroups()
			if err != nil {
				return err
			}
			beforeAccounts, _ := s.Store.LoadAccounts(false)
			removedAccounts, err := s.Store.RemoveAccountsOutsideGroups(groups)
			if err != nil {
				return err
			}
			for _, account := range removedAccounts {
				if s.Store.GetSetting("ddns_enabled", "0") != "1" {
					break
				}
				_ = s.Store.EnqueueJob(randomToken(16), "delete_ddns", strconv.FormatInt(account.ID, 10), map[string]any{"account": ddnsPayloadAccount(account), "before": ddnsPayloadAccounts(beforeAccounts)})
			}
			if s.Store.GetSetting("ddns_enabled", "0") == "1" {
				// The monitor will reconcile current records and remove stale names
				// on its next pass after a configuration change.
				_ = s.Store.SetSetting("last_ddns_reconcile", "0")
			}
			for _, group := range groups {
				if err := s.Store.ApplyGroupSettings(group); err != nil {
					return err
				}

			}
			return nil
		}()
		if err != nil {
			return warnings, err
		}
		for _, group := range groups {
			if s.Cloud != nil || s.CloudFactory != nil {
				if _, syncErr := s.syncGroup(group.GroupKey); syncErr != nil {
					s.Store.AddLog("warning", "账号组同步失败: "+syncErr.Error())
					warnings = append(warnings, "账号配置已保存，但部分实例同步未完成，请重试手动同步")
				}
			}
		}
	}
	return warnings, nil
}

func validateAccountRegionUniqueness(raw []any) error {
	seen := make(map[string]struct{}, len(raw))
	for _, value := range raw {
		encoded, err := json.Marshal(value)
		if err != nil {
			continue
		}
		var group app.AccountGroup
		if err := json.Unmarshal(encoded, &group); err != nil {
			continue
		}
		accessKeyID := strings.TrimSpace(group.AccessKeyID)
		regionID := strings.ToLower(strings.TrimSpace(group.RegionID))
		if accessKeyID == "" || regionID == "" {
			continue
		}
		key := accessKeyID + "|" + regionID
		if _, exists := seen[key]; exists {
			return fmt.Errorf("账号与区域组合重复：同一账号不能重复添加相同区域")
		}
		seen[key] = struct{}{}
	}
	return nil
}

func ddnsPayloadAccount(account app.Account) map[string]any {
	return map[string]any{"GroupKey": account.GroupKey, "AccessKeyID": account.AccessKeyID, "RegionID": account.RegionID, "InstanceID": account.InstanceID, "Remark": account.Remark, "InstanceName": account.InstanceName}
}

func ddnsPayloadAccounts(accounts []app.Account) []map[string]any {
	result := make([]map[string]any, 0, len(accounts))
	for _, account := range accounts {
		result = append(result, ddnsPayloadAccount(account))
	}
	return result
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := randomToken(12)
	groupKey := stringValue(data["accountGroupKey"])
	if groupKey == "" {
		s.error(w, 400, "请选择用于创建 ECS 的账号")
		return
	}
	instanceType := stringValue(data["instanceType"])
	if instanceType == "" {
		instanceType = "ecs.e-c4m1.large"
	}
	groups, _ := s.Store.LoadGroups()
	var group *app.AccountGroup
	for i := range groups {
		if groups[i].GroupKey == groupKey {
			group = &groups[i]
			break
		}
	}
	if group == nil {
		s.error(w, 400, "账号组不存在")
		return
	}
	regionID := strings.TrimSpace(stringValue(data["regionId"]))
	if regionID == "" {
		regionID = strings.TrimSpace(group.RegionID)
	}
	if regionID == "" {
		s.error(w, 400, "请选择区域")
		return
	}
	if !app.ValidRegionID(regionID) {
		s.error(w, 400, "地域 ID 格式无效")
		return
	}
	osKey := stringValue(data["osKey"])
	if osKey == "" {
		osKey = "debian_12"
	}
	publicMode := stringValue(data["publicIpMode"])
	if publicMode == "" {
		publicMode = "ecs_public_ip"
	}
	if publicMode != "ecs_public_ip" && publicMode != "eip" {
		s.error(w, 400, "公网 IP 类型无效")
		return
	}
	loginPort := loginPortForOS(osKey)
	name := stringValue(data["instanceName"])
	if name == "" {
		name = "launch-" + time.Now().Format("20060102-150405")
	}
	diskCategory := stringValue(data["systemDiskCategory"])
	if diskCategory == "" {
		diskCategory = "cloud_essd_entry"
	}
	diskSize := number(data["systemDiskSize"], 20)
	bandwidth := number(data["internetMaxBandwidthOut"], 10)
	if diskSize <= 0 {
		diskSize = 20
	}
	if bandwidth < 1 || bandwidth > 1000 || publicMode == "ecs_public_ip" && bandwidth > 100 {
		s.error(w, 400, "新建普通公网实例支持 1 至 100 Mbps。更高带宽请核对 EIP 配额。")
		return
	}
	data["accountGroupKey"], data["regionId"], data["instanceType"], data["osKey"] = groupKey, regionID, instanceType, osKey
	data["instanceName"], data["publicIpMode"], data["systemDiskCategory"], data["systemDiskSize"], data["internetMaxBandwidthOut"] = name, publicMode, diskCategory, diskSize, bandwidth
	data["loginPort"] = loginPort
	data["loginUser"] = loginUser(osKey)
	if stringValue(data["zoneId"]) == "" {
		data["zoneId"] = "待由云 API 选择"
	}
	if stringValue(data["clientCidrIp"]) == "" {
		ip := s.remoteIP(r)
		if ip == "" || ip == "::1" {
			ip = "127.0.0.1"
		}
		suffix := "/32"
		if strings.Contains(ip, ":") {
			suffix = "/128"
		}
		data["clientCidrIp"] = ip + suffix
	}
	if _, _, cidrErr := net.ParseCIDR(stringValue(data["clientCidrIp"])); cidrErr != nil {
		s.error(w, 400, "客户端来源 CIDR 无效")
		return
	}
	spotStrategy := stringValue(data["spotStrategy"])
	if spotStrategy != "SpotAsPriceGo" && spotStrategy != "SpotWithPriceLimit" {
		spotStrategy = "NoSpot"
	}
	spotPriceLimit := numberFloat(data["spotPriceLimit"])
	spotDuration := number(data["spotDuration"], 0)
	if spotDuration < 0 || spotDuration > 1 {
		s.error(w, 400, "抢占保护期仅支持 0 或 1 小时")
		return
	}
	if spotStrategy == "SpotWithPriceLimit" && spotPriceLimit <= 0 {
		s.error(w, 400, "请填写有效的最高出价")
		return
	}
	data["spotStrategy"] = spotStrategy
	data["spotPriceLimit"] = spotPriceLimit
	data["spotDuration"] = spotDuration
	data["saveSpotTemplate"] = truthy(data["saveSpotTemplate"])
	osLabel, imageID := osInfo(osKey)
	warnings := []any{"创建任务在后台异步执行，请确认安全组来源和按量费用后继续"}
	if spotStrategy != "NoSpot" {
		warnings = append(warnings, "已选择抢占式实例（Spot）：价格低廉但可能被阿里云按市场行情回收，建议勾选“回收自动重建”")
	}
	previewClient := s.Cloud
	if s.CloudFactory != nil {
		previewClient = s.CloudFactory(app.Account{AccessKeyID: group.AccessKeyID, AccessKeySecret: group.AccessKeySecret, RegionID: regionID, SiteType: group.SiteType})
	}
	if previewClient != nil {
		preflight, ok := previewClient.(cloud.PreflightClient)
		if !ok {
			s.error(w, 503, "当前云客户端不支持 ECS 创建预检")
			return
		}
		typeInfo, typeErr := preflight.DescribeInstanceType(r.Context(), regionID, instanceType)
		if typeErr != nil {
			s.error(w, 400, "实例规格预检失败: "+typeErr.Error())
			return
		}
		architecture := normalizeArchitecture(stringValue(typeInfo["CpuArchitecture"]))
		var zones []map[string]any
		var zoneErr error
		if spotPreflight, ok := previewClient.(cloud.SpotPreflightClient); ok && spotStrategy != "NoSpot" {
			zones, zoneErr = spotPreflight.DescribeAvailableZonesWithSpot(r.Context(), regionID, instanceType, diskCategory, spotStrategy)
		} else {
			zones, zoneErr = preflight.DescribeAvailableZones(r.Context(), regionID, instanceType, diskCategory)
		}
		if zoneErr != nil || len(zones) == 0 {
			if zoneErr == nil {
				zoneErr = fmt.Errorf("没有可用区库存")
			}
			s.error(w, 400, "可用区预检失败: "+zoneErr.Error())
			return
		}
		requestedZone := stringValue(data["zoneId"])
		zoneWasRequested := requestedZone != "" && requestedZone != "待由云 API 选择"
		if requestedZone == "" || requestedZone == "待由云 API 选择" {
			requestedZone = firstMapString(zones, "ZoneId", "zoneId")
		}
		if requestedZone == "" {
			s.error(w, 400, "云 API 未返回可用区")
			return
		}
		if zoneWasRequested && !containsMapValue(zones, requestedZone, "ZoneId", "zoneId") {
			s.error(w, 400, "所选可用区没有当前规格库存")
			return
		}
		data["zoneId"] = requestedZone
		var images []map[string]any
		var imageErr error
		if imageProvider, ok := previewClient.(interface {
			DescribeImagesForArchitecture(context.Context, string, string, string) ([]map[string]any, error)
		}); ok {
			images, imageErr = imageProvider.DescribeImagesForArchitecture(r.Context(), regionID, osKey, architecture)
		} else {
			imageProvider, imageOK := previewClient.(interface {
				DescribeImages(context.Context, string, string) ([]map[string]any, error)
			})
			if imageOK {
				images, imageErr = imageProvider.DescribeImages(r.Context(), regionID, osKey)
			} else {
				imageErr = fmt.Errorf("云客户端不支持镜像查询")
			}
		}
		if imageErr != nil || len(images) == 0 {
			if imageErr == nil {
				imageErr = fmt.Errorf("未找到匹配的可用系统镜像")
			}
			s.error(w, 400, "系统镜像预检失败: "+imageErr.Error())
			return
		}
		if explicitImage := stringValue(data["imageId"]); explicitImage != "" {
			imageID = explicitImage
		} else {
			imageID = firstMapString(images, "ImageId", "imageId")
		}
		if imageID == "" {
			s.error(w, 400, "镜像预检未返回 ImageId")
			return
		}
		if options, diskErr := diskOptionsFor(r, preflight, regionID, requestedZone, instanceType, spotStrategy); diskErr != nil {
			s.error(w, 400, "系统盘预检失败: "+diskErr.Error())
			return
		} else if len(options) > 0 {
			selected := selectDiskOption(options, diskCategory)
			diskCategory = stringValue(selected["value"])
			minSize, maxSize := number(selected["min"], 20), number(selected["max"], 32768)
			if diskSize < minSize {
				diskSize = minSize
			}
			if diskSize > maxSize {
				diskSize = maxSize
			}
			data["systemDiskMin"], data["systemDiskMax"] = minSize, maxSize
		} else {
			s.error(w, 400, "当前规格没有可用系统盘类型")
			return
		}
	} else if stringValue(data["imageId"]) != "" {
		imageID = stringValue(data["imageId"])
	}
	data["zoneId"], data["imageId"], data["systemDiskCategory"], data["systemDiskSize"] = stringValue(data["zoneId"]), imageID, diskCategory, diskSize
	nowUnix := time.Now().Unix()
	data["_previewCreatedAt"] = nowUnix
	s.mu.Lock()
	for k, existing := range s.previews {
		if ts := int64(numberFloat(existing["_previewCreatedAt"])); ts <= 0 || nowUnix-ts > 15*60 {
			delete(s.previews, k)
		}
	}
	for len(s.previews) >= 64 {
		oldestKey := ""
		var oldestTS int64 = math.MaxInt64
		for k, existing := range s.previews {
			ts := int64(numberFloat(existing["_previewCreatedAt"]))
			if oldestKey == "" || ts < oldestTS {
				oldestKey = k
				oldestTS = ts
			}
		}
		if oldestKey == "" {
			break
		}
		delete(s.previews, oldestKey)
	}
	s.previews[id] = data
	s.mu.Unlock()
	minDisk, maxDisk := number(data["systemDiskMin"], 20), number(data["systemDiskMax"], 32768)
	summary := map[string]any{"account": map[string]any{"label": group.Remark, "groupKey": group.GroupKey, "accessKeyId": maskAccessKey(group.AccessKeyID)}, "regionId": data["regionId"], "zoneId": data["zoneId"], "instanceType": instanceType, "instanceName": name, "osKey": osKey, "osLabel": osLabel, "imageId": imageID, "loginUser": loginUser(osKey), "loginPort": loginPort, "clientCidrIp": data["clientCidrIp"], "spotStrategy": spotStrategy, "spotPriceLimit": spotPriceLimit, "spotDuration": spotDuration, "saveSpotTemplate": data["saveSpotTemplate"], "systemDisk": map[string]any{"category": diskCategory, "size": diskSize, "min": minDisk, "max": maxDisk, "unit": "GB"}, "network": map[string]any{"vpc": map[string]any{"name": "ecs-controller", "cidr": "192.168.0.0/16"}, "vswitch": map[string]any{"name": "ecs-controller", "cidr": "192.168.0.0/24"}, "securityGroup": map[string]any{"name": "ecs-controller", "cidr": stringValue(data["clientCidrIp"]), "rules": []string{fmt.Sprintf("TCP %d / %s", loginPort, stringValue(data["clientCidrIp"]))}}}, "internetMaxBandwidthOut": bandwidth, "publicIpMode": publicMode, "publicIpModeLabel": map[string]string{"eip": "EIP 弹性公网 IP", "ecs_public_ip": "ECS 普通公网 IP"}[publicMode], "accountGroupKey": groupKey}
	if summary["publicIpModeLabel"] == "" {
		summary["publicIpModeLabel"] = publicMode
	}
	s.json(w, 200, map[string]any{"success": true, "previewId": id, "summary": summary, "pricing": map[string]any{"message": "价格预览需接入 BSS 预估 API，最终费用以阿里云账单为准"}, "warnings": warnings})
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止创建云端 ECS 实例")
		return
	}
	if !truthy(data["confirmed"]) {
		s.error(w, 400, "请先确认配置清单和费用提示")
		return
	}
	id := stringValue(data["previewId"])
	s.mu.Lock()
	payload, ok := s.previews[id]
	if ok {
		delete(s.previews, id)
	}
	s.mu.Unlock()
	if !ok {
		s.error(w, 400, "配置清单已过期，请重新预检")
		return
	}
	createdAt := int64(numberFloat(payload["_previewCreatedAt"]))
	if createdAt <= 0 || time.Now().Unix()-createdAt > 15*60 {
		s.error(w, 400, "配置清单已过期，请重新预检")
		return
	}
	delete(payload, "_previewCreatedAt")
	if stringValue(payload["loginPassword"]) == "" {
		payload["loginPassword"] = generatePassword()
		payload["loginUser"] = loginUser(stringValue(payload["osKey"]))
	}
	if err := s.Store.BlockCurrentlyStoppedInstances(); err != nil {
		s.error(w, 500, "无法锁定已有停机实例的自动开机状态")
		return
	}
	groupKey := stringValue(payload["accountGroupKey"])
	region := stringValue(payload["regionId"])
	instanceType := stringValue(payload["instanceType"])
	taskID := randomToken(16)
	if err := s.Store.CreateTask(taskID, id, groupKey, region, instanceType, payload); err != nil {
		s.error(w, 400, "任务创建失败")
		return
	}
	if err := s.Store.EnqueueJob(taskID, "create_ecs", taskID, payload); err != nil {
		s.error(w, 500, "任务入队失败")
		return
	}
	s.json(w, 202, map[string]any{"success": true, "queued": true, "taskId": taskID, "data": map[string]any{"task_id": taskID, "status": "queued"}})
}

func (s *Server) diskOptions(w http.ResponseWriter, r *http.Request, data map[string]any) {
	groupKey := stringValue(data["accountGroupKey"])
	groups, _ := s.Store.LoadGroups()
	var group *app.AccountGroup
	for i := range groups {
		if groups[i].GroupKey == groupKey {
			group = &groups[i]
			break
		}
	}
	if group == nil {
		s.error(w, 400, "账号组不存在")
		return
	}
	regionID := strings.TrimSpace(stringValue(data["regionId"]))
	if regionID == "" {
		regionID = strings.TrimSpace(group.RegionID)
	}
	if !app.ValidRegionID(regionID) {
		s.error(w, 400, "地域 ID 格式无效")
		return
	}
	instanceType := stringValue(data["instanceType"])
	if instanceType == "" {
		instanceType = "ecs.e-c4m1.large"
	}
	client := s.Cloud
	if s.CloudFactory != nil {
		client = s.CloudFactory(app.Account{AccessKeyID: group.AccessKeyID, AccessKeySecret: group.AccessKeySecret, RegionID: group.RegionID, SiteType: group.SiteType})
	}
	if client == nil {
		s.json(w, 200, map[string]any{"success": true, "data": map[string]any{"options": []map[string]any{{"value": "cloud_essd_entry", "label": "ESSD Entry", "min": 20, "max": 32768, "unit": "GB"}, {"value": "cloud_essd", "label": "ESSD", "min": 20, "max": 32768, "unit": "GB"}}, "regionId": regionID, "zoneId": ""}})
		return
	}
	preflight, ok := client.(cloud.PreflightClient)
	if !ok {
		s.error(w, 503, "当前云客户端不支持系统盘预检")
		return
	}
	spotStrategy := stringValue(data["spotStrategy"])
	var zones []map[string]any
	var err error
	if spotPreflight, ok := client.(cloud.SpotPreflightClient); ok && (spotStrategy == "SpotAsPriceGo" || spotStrategy == "SpotWithPriceLimit") {
		zones, err = spotPreflight.DescribeAvailableZonesWithSpot(r.Context(), regionID, instanceType, stringValue(data["systemDiskCategory"]), spotStrategy)
	} else {
		zones, err = preflight.DescribeAvailableZones(r.Context(), regionID, instanceType, stringValue(data["systemDiskCategory"]))
	}
	if err != nil || len(zones) == 0 {
		if err == nil {
			err = fmt.Errorf("没有可用区库存")
		}
		s.error(w, 400, "可用区预检失败: "+err.Error())
		return
	}
	zoneID := stringValue(data["zoneId"])
	if zoneID == "" {
		zoneID = firstMapString(zones, "ZoneId", "zoneId")
	}
	options, err := diskOptionsFor(r, preflight, regionID, zoneID, instanceType, spotStrategy)
	if err != nil {
		s.error(w, 400, "系统盘预检失败: "+err.Error())
		return
	}
	s.json(w, 200, map[string]any{"success": true, "data": map[string]any{"options": options, "regionId": regionID, "zoneId": zoneID, "instanceType": instanceType}})
}
func (s *Server) task(w http.ResponseWriter, r *http.Request, data map[string]any, consume bool) {
	taskID := fallback(stringValue(data["taskId"]), r.URL.Query().Get("taskId"))
	task, err := s.Store.GetTask(taskID)
	if errors.Is(err, os.ErrNotExist) || err != nil {
		s.error(w, 404, "任务不存在")
		return
	}
	if consume && task.Status == "success" {
		if consumed, consumeErr := s.Store.ConsumeTaskPassword(taskID); consumeErr == nil {
			task = consumed
		} else {
			s.error(w, 500, "任务凭据读取失败")
			return
		}
	}
	s.json(w, 200, map[string]any{"success": true, "data": taskResponse(task)})
}

// taskResponse keeps the legacy snake_case API while also exposing the
// camelCase fields used by the existing Vue client during result display.
func taskResponse(task *app.EcsTask) map[string]any {
	return map[string]any{
		"task_id": task.TaskID, "taskId": task.TaskID,
		"preview_id": task.PreviewID, "previewId": task.PreviewID,
		"account_group_key": task.GroupKey, "accountGroupKey": task.GroupKey,
		"region_id": task.RegionID, "regionId": task.RegionID,
		"instance_type": task.InstanceType, "instanceType": task.InstanceType,
		"status": task.Status, "step": task.Step,
		"error_message": task.ErrorMessage, "errorMessage": task.ErrorMessage,
		"instance_id": task.InstanceID, "instanceId": task.InstanceID,
		"public_ip": task.PublicIP, "publicIp": task.PublicIP,
		"login_user": task.LoginUser, "loginUser": task.LoginUser,
		"login_password": task.LoginPassword, "loginPassword": task.LoginPassword,
		"payload": task.Payload, "created_at": task.CreatedAt, "updated_at": task.UpdatedAt,
	}
}

func (s *Server) isOperationLocked(a app.Account) bool {
	return a.IsDeleted == 1 || a.CloudPresence == "missing" || a.InstanceStatus == "Releasing" || s.Store.AccountHasCriticalEIPSwitch(a.ID)
}

func (s *Server) control(w http.ResponseWriter, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止实例开关机操作")
		return
	}
	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()
	id := int64(number(data["accountId"], 0))
	a, err := s.Store.Account(id, false)
	if err != nil {
		s.error(w, 404, "账号不存在")
		return
	}
	if a.CloudPresence == "missing" {
		s.error(w, 409, "云端实例不存在，正在等待全量对账确认")
		return
	}
	if s.isOperationLocked(*a) {
		s.error(w, 409, "实例正在释放或更换公网 IP，暂不支持此操作")
		return
	}
	action := stringValue(data["action"])
	if action != "start" && action != "stop" {
		s.error(w, 400, "无效的操作类型")
		return
	}
	client := s.Cloud
	if s.CloudFactory != nil {
		client = s.CloudFactory(*a)
	}
	if client == nil {
		s.cloudUnavailable(w)
		return
	}
	if action == "start" {
		err = client.StartInstance(rctx(), a.RegionID, a.InstanceID)
		if err == nil {
			_ = s.Store.ClearTrafficStop(*a)
			_ = s.Store.SetSetting(fmt.Sprintf("dns_verify_pending_%d", id), "1")
			_ = s.Store.SetSetting(fmt.Sprintf("quiet_window_%d", id), "")
			go func(acc app.Account) {
				_ = s.helperWorker().SyncBoundDNSForAccount(rctx(), acc, true, false)
			}(*a)
		}
	} else {
		requestedMode := stringValue(data["shutdownMode"])
		if requestedMode == "" {
			requestedMode = a.PreferredStopMode
		}
		forceStop := truthy(data["forceStop"]) || s.Store.GetSetting("force_stop", "0") == "1"
		_, fellBack, stopErr := cloud.StopWithPreferredMode(rctx(), client, a.RegionID, a.InstanceID, requestedMode, s.Store.GetSetting("shutdown_mode", "KeepCharging"), forceStop)
		err = stopErr
		if err == nil && fellBack {
			s.Store.AddLog("warning", fmt.Sprintf("实例 %s 不支持节省停机 (StopCharging)，已自动回退为普通停机 (KeepCharging)", a.InstanceID))
		}
	}
	if err != nil {
		s.error(w, 400, err.Error())
		return
	}
	newStatus := map[bool]string{true: "Starting", false: "Stopping"}[action == "start"]
	_ = s.Store.UpdateAccountStatus(id, a.TrafficUsed, newStatus, time.Now().Unix(), nil)
	if err := s.Store.SetAutoStartBlocked(id, action == "stop"); err != nil {
		s.error(w, 500, "实例状态已提交，但自动开机状态保存失败: "+err.Error())
		return
	}
	if err := s.Store.SetScheduleStopActive(id, false); err != nil {
		s.error(w, 500, "实例状态已提交，但定时停机状态保存失败: "+err.Error())
		return
	}
	s.Store.AddLog("info", a.InstanceID+" 已提交"+map[bool]string{true: "开机", false: "停机"}[action == "start"]+"指令（控制台 / API）")
	go s.dispatchEvent(rctx(), notify.Event{Title: "实例控制指令已提交", Summary: fmt.Sprintf("%s 已提交%s指令", accountDisplay(*a), map[string]string{"start": "开机", "stop": "停机"}[action]), AccountID: accountDisplay(*a), Text: fmt.Sprintf("【ECS 控制台】实例控制指令已提交\n实例: %s\n实例 ID: %s\n区域: %s\n动作: %s\n时间: %s", accountDisplay(*a), a.InstanceID, a.RegionID, action, app.BillingNow(time.Now()).Format("2006-01-02 15:04:05")), Fields: map[string]string{"instance_id": a.InstanceID, "action": action, "region": a.RegionID}})
	s.json(w, 200, map[string]any{"success": true})
}
func (s *Server) deleteInstance(w http.ResponseWriter, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止释放云端实例")
		return
	}
	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()
	id := int64(number(data["accountId"], 0))
	a, err := s.Store.Account(id, false)
	if err != nil {
		s.error(w, 404, "账号不存在")
		return
	}
	if a.CloudPresence == "missing" {
		s.error(w, 409, "云端实例不存在，系统将自动归档本地记录")
		return
	}
	if s.Store.AccountHasCriticalEIPSwitch(a.ID) {
		s.error(w, 409, "实例正在更换公网 IP，请等待完成后再释放")
		return
	}
	if s.Cloud == nil && s.CloudFactory == nil {
		s.cloudUnavailable(w)
		return
	}
	if a.InstanceStatus == "Releasing" {
		s.json(w, 202, map[string]any{"success": true, "queued": true})
		return
	}
	if err = s.Store.MarkReleasing(id); err != nil {
		s.error(w, 500, "无法锁定释放任务")
		return
	}
	jobID := randomToken(16)
	if err = s.Store.EnqueueJob(jobID, "delete_instance", strconv.FormatInt(id, 10), map[string]any{"accountId": id, "forceStop": truthy(data["forceStop"])}); err != nil {
		_ = s.Store.SetInstanceStatus(id, a.InstanceStatus)
		s.error(w, 500, "释放任务入队失败")
		return
	}
	go s.dispatchEvent(rctx(), notify.Event{Title: "实例释放已提交", Summary: "实例已进入后台释放队列。", AccountID: accountDisplay(*a), Text: fmt.Sprintf("【ECS 控制台】实例释放已提交\n实例: %s\n实例 ID: %s\n区域: %s\n后台队列会继续处理 ECS、EIP 和 DDNS 清理。", accountDisplay(*a), a.InstanceID, a.RegionID), Fields: map[string]string{"instance_id": a.InstanceID, "region": a.RegionID, "action": "release"}})
	s.json(w, 202, map[string]any{"success": true, "queued": true, "jobId": jobID})
}
func (s *Server) replaceIP(w http.ResponseWriter, data map[string]any) {
	if s.Store.GetSetting("dry_run", "0") == "1" {
		s.error(w, http.StatusConflict, "当前处于模拟演练模式 (Dry-Run)，已禁止更换公网 IP")
		return
	}
	s.Store.ActionMu.Lock()
	defer s.Store.ActionMu.Unlock()
	id := int64(number(data["accountId"], 0))
	a, err := s.Store.Account(id, false)
	if err != nil {
		s.error(w, 404, "账号不存在")
		return
	}
	if a.CloudPresence == "missing" {
		s.error(w, 409, "云端实例不存在，无法更换公网 IP")
		return
	}
	if a.InstanceStatus == "Releasing" {
		s.error(w, 409, "实例正在释放中，无法更换公网 IP")
		return
	}
	if a.SoftBreakerState != "" {
		s.error(w, 409, "实例当前处于软熔断保护中，请先恢复网络后再更换公网 IP")
		return
	}
	if s.isOperationLocked(*a) {
		s.error(w, 409, "该实例正在执行更换 IP 任务或已被锁定，请等待完成后再操作")
		return
	}
	client := s.clientForAccount(*a)
	if client == nil {
		s.cloudUnavailable(w)
		return
	}
	allowUnmanaged := truthy(data["allowUnmanaged"])
	if a.PublicIPMode != "eip" || a.EIPAllocationID == "" {
		s.error(w, 400, "当前实例未绑定弹性公网 IP（EIP），无法直接更换")
		return
	}
	if !a.EIPManaged && !allowUnmanaged {
		s.error(w, 400, "当前 EIP 非本控制台创建，请勾选确认更换存量 EIP 后重试")
		return
	}
	oldAllocationID, oldIP := a.EIPAllocationID, a.PublicIP
	if eipCli, ok := client.(cloud.EIPReplacementClient); ok {
		prof, profErr := eipCli.InspectEIPProfile(rctx(), a.RegionID, oldAllocationID)
		if profErr != nil {
			s.error(w, 400, "读取云端 EIP 配置失败，无法安全执行旧版更换: "+profErr.Error())
			return
		}
		if prof != nil {
			if pkgID := strings.TrimSpace(prof.BandwidthPackageID); pkgID != "" {
				s.error(w, 409, fmt.Sprintf("当前 EIP 已加入共享带宽包 (%s)，旧版接口不支持安全迁移共享带宽包；请使用新版安全更换 IP（start_eip_replace）", pkgID))
				return
			}
			if strings.EqualFold(strings.TrimSpace(prof.ChargeType), "PrePaid") {
				s.error(w, 409, "当前 EIP 为包年包月 (PrePaid)，不支持旧版直接释放更换；请使用新版安全更换 IP（start_eip_replace）核对配置")
				return
			}
			if prof.DeletionProtection {
				s.error(w, 409, "当前 EIP 已开启删除保护，旧版直接更换会导致旧 EIP 无法释放；请使用新版安全更换 IP（start_eip_replace）或先关闭删除保护")
				return
			}
			if prof.HasReservationData {
				s.error(w, 409, "当前 EIP 存在未生效变配或续费订单，暂不支持更换；请稍后使用新版安全更换 IP（start_eip_replace）")
				return
			}
			if prof.InstanceID != "" && prof.InstanceID != a.InstanceID {
				s.error(w, 409, fmt.Sprintf("云端 EIP 当前绑定实例 (%s) 与本地记录 (%s) 不一致，请先同步实例后再使用新版安全更换 IP（start_eip_replace）", prof.InstanceID, a.InstanceID))
				return
			}
		}
	}
	alloc, ip, err := allocateEIP(rctx(), client, a.RegionID, maxInt(a.InternetBandwidth, 1))
	if err != nil {
		s.error(w, 400, err.Error())
		return
	}
	if err = client.UnassociateEIP(rctx(), a.RegionID, oldAllocationID); err != nil && !cloud.IsNotFound(err) {
		_ = client.ReleaseEIP(rctx(), a.RegionID, alloc)
		s.error(w, 400, "旧 EIP 解绑失败: "+err.Error())
		return
	}
	if adv, ok := client.(cloud.AdvancedInstanceClient); ok {
		if waitErr := adv.WaitEIPStatus(rctx(), a.RegionID, oldAllocationID, "Available", 25*time.Second); waitErr != nil {
			releaseErr := client.ReleaseEIP(rctx(), a.RegionID, alloc)
			msg := "旧 EIP 解绑状态未确认，请核对旧地址绑定状态"
			if releaseErr != nil {
				msg += "，新 EIP 清理失败，请检查 " + alloc
			}
			s.Store.AddLog("error", a.InstanceID+" "+msg)
			s.error(w, 409, msg)
			return
		}
	}
	if err = client.AssociateEIP(rctx(), a.RegionID, alloc, a.InstanceID); err != nil {
		msg := "新 EIP 绑定失败: " + err.Error()
		if e := client.AssociateEIP(rctx(), a.RegionID, oldAllocationID, a.InstanceID); e != nil {
			msg += "，旧地址恢复失败，请立即核对"
		}
		if e := client.ReleaseEIP(rctx(), a.RegionID, alloc); e != nil {
			msg += "，新地址未释放 " + alloc
		}
		s.Store.AddLog("error", a.InstanceID+" "+msg)
		s.error(w, 400, msg)
		return
	}
	if adv, ok := client.(cloud.AdvancedInstanceClient); ok {
		if waitErr := adv.WaitEIPStatus(rctx(), a.RegionID, alloc, "InUse", 20*time.Second); waitErr != nil {
			s.Store.AddLog("warning", "新地址绑定尚未确认 "+a.InstanceID+" "+alloc+"，保留原 EIP "+oldAllocationID)
			s.error(w, 409, "未确认新 EIP 绑定完成，已保留旧地址，请同步后核对")
			return
		}
	}
	if err = client.ReleaseEIP(rctx(), a.RegionID, oldAllocationID); err != nil && !cloud.IsNotFound(err) {
		s.Store.AddLog("warning", "旧 EIP 释放失败: "+err.Error())
	}
	if err := s.Store.UpdateNetwork(id, map[string]any{"eip_allocation_id": alloc, "eip_address": ip, "public_ip": ip, "public_ip_mode": "eip", "eip_managed": true}); err != nil {
		s.error(w, 500, "新 EIP 已绑定，但本地状态保存失败: "+err.Error())
		return
	}
	a.PublicIP, a.EIPAllocationID, a.EIPAddress, a.EIPManaged = ip, alloc, ip, true
	s.Store.AddLog("info", a.InstanceID+" 更换公网地址 "+oldIP+" → "+ip)
	// Immediately sync DDNS and any explicit bound DNS records so DNS points to the new IP right away.
	if s.Store.GetSetting("ddns_enabled", "0") == "1" {
		_ = s.Store.SetSetting("last_ddns_reconcile", "0")
	}
	go s.helperWorker().SyncDDNSForAccount(rctx(), *a)
	go s.dispatchEvent(rctx(), notify.Event{Title: "公网 IP 已更换", Summary: fmt.Sprintf("%s 的公网 IP 已更换", accountDisplay(*a)), AccountID: accountDisplay(*a), Text: fmt.Sprintf("【ECS 控制台】公网 IP 已更换\n实例: %s\n旧 IP: %s\n新 IP: %s\n区域: %s", accountDisplay(*a), oldIP, ip, a.RegionID), Fields: map[string]string{"old_ip": oldIP, "new_ip": ip, "instance_id": a.InstanceID}})
	s.json(w, 200, map[string]any{"success": true, "message": "公网 IP 已更换，DDNS 将同步更新", "data": map[string]any{"publicIp": ip, "publicIpMode": "eip", "eipAllocationId": alloc, "eipAddress": ip, "internetMaxBandwidthOut": a.InternetBandwidth}})
}

func allocateEIP(ctx context.Context, client cloud.Client, region string, bandwidth int) (string, string, error) {
	if bandwidthClient, ok := client.(cloud.BandwidthEIPClient); ok {
		return bandwidthClient.AllocateEIPWithBandwidth(ctx, region, bandwidth)
	}
	return client.AllocateEIP(ctx, region)
}

func cmsTrafficErrorMessage(err error) string {
	if cloud.IsMetricNoDataError(err) {
		return "云端数据尚未更新，请稍后再试"
	}
	return "CMS 实例流量暂不可用: " + err.Error()
}

func (s *Server) refreshAccount(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["id"], number(data["accountId"], 0)))
	a, err := s.Store.Account(id, false)
	if err != nil {
		s.error(w, 404, "账号不存在")
		return
	}
	client := s.Cloud
	if s.CloudFactory != nil {
		client = s.CloudFactory(*a)
	}
	if client == nil {
		s.cloudUnavailable(w)
		return
	}
	instance, err := client.DescribeInstance(rctx(), a.RegionID, a.InstanceID)
	if err != nil {
		if cloud.IsNotFound(err) {
			if s.Store.GetSetting("dry_run", "0") == "1" {
				s.Store.AddLog("info", "手动刷新发现云端实例不存在，当前处于模拟演练模式 (Dry-Run)，已保留本地记录")
				s.error(w, http.StatusConflict, "云端未找到实例（当前处于模拟演练模式 Dry-Run，已保留本地记录）")
				return
			}
			s.Store.ActionMu.Lock()
			beforeAccounts, _ := s.Store.LoadAccounts(false)
			removed, cleanupErr := s.Store.PurgeCloudMissing(a.AccessKeyID, a.RegionID, a.InstanceID)
			if cleanupErr == nil && removed && s.Store.GetSetting("ddns_enabled", "0") == "1" {
				payload := map[string]any{"account": ddnsPayloadAccount(*a), "before": ddnsPayloadAccounts(beforeAccounts)}
				if enqueueErr := s.Store.EnqueueJob(randomToken(16), "delete_ddns", strconv.FormatInt(a.ID, 10), payload); enqueueErr != nil {
					s.Store.AddLog("warning", "云端实例已清理，但 DDNS 清理任务入队失败: "+enqueueErr.Error())
				}
				_ = s.Store.SetSetting("last_ddns_reconcile", "0")
			}
			s.Store.ActionMu.Unlock()
			if cleanupErr != nil {
				s.error(w, 500, "清理云端不存在实例失败: "+cleanupErr.Error())
				return
			}
			s.Store.AddLog("info", "手动刷新确认云端实例不存在，已从列表移除；未完成的释放任务会继续保留")
			s.error(w, 404, "云端实例不存在，已从面板移除")
			return
		}
		s.error(w, 400, err.Error())
		return
	}
	a.InstanceStatus, a.PublicIP, a.PrivateIP, a.InstanceType = instance.Status, instance.PublicIP, instance.PrivateIP, instance.InstanceType
	if instance.PublicIPv6 != "" {
		a.PublicIPv6 = instance.PublicIPv6
	}
	if instance.InternetChargeType != "" {
		a.InternetChargeType = instance.InternetChargeType
	}
	a.CPU, a.Memory, a.OSName = instance.CPU, instance.Memory, instance.OSName
	if a.PublicIPMode == "eip" && a.EIPAddress != "" {
		a.PublicIP = a.EIPAddress
	}
	now := time.Now()
	bjNow := app.BillingNow(now)
	a.LastSeenAt, a.MissingCount, a.MissingSince, a.CloudPresence = now.Unix(), 0, 0, "present"
	month := bjNow.Format("2006-01")
	acctCycle := app.BillingCycleKey(now, a.TrafficResetDay)
	if a.TrafficBillingMonth != "" && a.TrafficBillingMonth != acctCycle {
		a.TrafficUsed = 0
	}
	a.TrafficBillingMonth = acctCycle
	reading, metricErr := s.helperWorker().SampleTraffic(rctx(), client, *a, now)
	if metricErr == nil {
		a.TrafficUsed = reading.GB
		a.TrafficAPIStatus, a.TrafficAPIMessage = "ok", ""
		a.ProtectionSuspended, a.ProtectionSuspendReason = false, ""
		_ = s.Store.AddTrafficHistory(a.ID, a.TrafficUsed, now)
	} else {
		a.TrafficAPIStatus = "error"
		a.TrafficAPIMessage = cmsTrafficErrorMessage(metricErr)
		a.ProtectionSuspended = true
		a.ProtectionSuspendReason = "traffic_api_error"
	}
	if cdtTraffic, cdtErr := client.GetTraffic(rctx(), a.RegionID); cdtErr == nil && cdtTraffic >= 0 && !math.IsNaN(cdtTraffic) && !math.IsInf(cdtTraffic, 0) {
		if scope := s.Store.PoolKeyForAccount(*a); scope != "" {
			_ = s.Store.SetSharedBillingCache(scope, "cdt_traffic", month, map[string]any{"traffic": cdtTraffic})
		}
		_ = s.Store.SetBillingCache(a.ID, "cdt_traffic", month, map[string]any{"traffic": cdtTraffic})
		_ = s.Store.SetBillingCache(a.ID, "cdt_protection", month, map[string]any{"traffic": cdtTraffic})
		if metricErr != nil {
			a.ProtectionSuspended, a.ProtectionSuspendReason = false, ""
		}
	}
	var billingErr error
	if s.Store.GetSetting("enable_billing", "0") == "1" {
		scopeKey := app.BillingScopeKey(a.AccessKeyID, a.SiteType)
		if billingClient, ok := client.(cloud.BillingClient); ok {
			if cached, ok := s.Store.GetSharedBillingCache(scopeKey, "balance", "", 6*time.Hour); ok {
				_ = s.Store.SetBillingCache(a.ID, "balance", "", cached)
			} else if _, cacheOK := s.Store.GetBillingCache(a.ID, "balance", "", 6*time.Hour); !cacheOK {
				if balance, currency, err := billingClient.GetAccountBalance(rctx(), a.SiteType); err == nil {
					_ = s.Store.SetSharedBillingCache(scopeKey, "balance", "", map[string]any{"balance": balance, "currency": currency})
					_ = s.Store.SetBillingCache(a.ID, "balance", "", map[string]any{"balance": balance, "currency": currency})
				} else {
					billingErr = err
					_ = s.Store.SetBillingCache(a.ID, "balance", "", map[string]any{"error": err.Error()})
				}
			}
			if cached, ok := s.Store.GetSharedBillingCache(scopeKey, "bill_overview", month, 6*time.Hour); ok {
				_ = s.Store.SetBillingCache(a.ID, "bill_overview", month, cached)
			} else if _, cacheOK := s.Store.GetBillingCache(a.ID, "bill_overview", month, 6*time.Hour); !cacheOK {
				if sc, ok := client.(cloud.BillOverviewSummaryClient); ok {
					if summary, err := sc.GetBillOverviewSummary(rctx(), a.SiteType, month); err == nil && summary != nil {
						payload := worker.BillingOverviewCachePayload(summary)
						_ = s.Store.SetSharedBillingCache(scopeKey, "bill_overview", month, payload)
						_ = s.Store.SetBillingCache(a.ID, "bill_overview", month, payload)
					} else if err != nil {
						billingErr = err
						_ = s.Store.SetBillingCache(a.ID, "bill_overview", month, map[string]any{"error": err.Error()})
					}
				} else if total, currency, err := billingClient.GetBillOverview(rctx(), a.SiteType, month); err == nil {
					_ = s.Store.SetSharedBillingCache(scopeKey, "bill_overview", month, map[string]any{"monthly_cost": total, "currency": currency, "cost_currency": currency})
					_ = s.Store.SetBillingCache(a.ID, "bill_overview", month, map[string]any{"monthly_cost": total, "currency": currency, "cost_currency": currency})
				} else {
					billingErr = err
					_ = s.Store.SetBillingCache(a.ID, "bill_overview", month, map[string]any{"error": err.Error()})
				}
			}
		} else if _, ok := s.Store.GetBillingCache(a.ID, "instance_bill", month, 6*time.Hour); !ok {
			balance, cost, currency, err := client.GetBilling(rctx(), a.SiteType, a.InstanceID, month)
			if err != nil {
				billingErr = err
				_ = s.Store.SetBillingCache(a.ID, "instance_bill", month, map[string]any{"error": err.Error()})
			} else {
				_ = s.Store.SetBillingCache(a.ID, "instance_bill", month, map[string]any{"balance": balance, "monthly_cost": cost, "currency": currency})
			}
		}
	}
	a.UpdatedAt = now.Unix()
	a.HealthStatus = "ok"
	if err := s.Store.SaveObservation(*a); err != nil {
		s.error(w, 500, "账号状态保存失败")
		return
	}
	response := map[string]any{"success": true, "traffic_status": a.TrafficAPIStatus, "traffic_message": a.TrafficAPIMessage}
	if billingErr != nil {
		response["billing_error"] = "账单查询失败: " + billingErr.Error()
	}
	s.json(w, 200, response)
}

func (s *Server) syncGroupAction(w http.ResponseWriter, data map[string]any) {
	count, err := s.syncGroup(stringValue(data["groupKey"]))
	if err != nil {
		s.error(w, 400, err.Error())
		return
	}
	s.json(w, 200, map[string]any{"success": true, "count": count})
}

func (s *Server) syncAllInstances(w http.ResponseWriter) {
	groups, err := s.Store.LoadGroups()
	if err != nil {
		s.error(w, 500, "读取账号组失败: "+err.Error())
		return
	}
	var failures []string
	for _, group := range groups {
		if _, err := s.syncGroup(group.GroupKey); err != nil {
			failures = append(failures, group.GroupKey+": "+err.Error())
		}
	}
	// Also sweep rows that no configured group covers, so a manual sync always
	// ends with the same instance count as the Aliyun console.
	s.purgeOrphanedInstances(groups, &failures)
	if len(failures) > 0 {
		s.error(w, 400, "部分账号组同步失败: "+strings.Join(failures, "; "))
		return
	}
	s.status(w)
}

// purgeOrphanedInstances removes rows whose (access key, region) pair is no
// longer part of any configured group and whose cloud instance is confirmed
// gone. Errors are collected so one failing account cannot hide the others.
func (s *Server) purgeOrphanedInstances(groups []app.AccountGroup, failures *[]string) {
	orphans, err := inventory.OrphanGroups(s.Store, groups)
	if err != nil {
		*failures = append(*failures, "读取待清理实例失败: "+err.Error())
		return
	}
	for _, group := range orphans {
		client := s.Cloud
		if s.CloudFactory != nil {
			client = s.CloudFactory(app.Account{AccessKeyID: group.AccessKeyID, AccessKeySecret: group.AccessKeySecret, RegionID: group.RegionID, SiteType: group.SiteType})
		}
		if client == nil {
			continue
		}
		if _, purgeErr := inventory.PurgeAbsent(rctx(), s.Store, group, client, time.Now(), s.Log.Printf); purgeErr != nil {
			*failures = append(*failures, group.RegionID+": "+purgeErr.Error())
		}
	}
}

func (s *Server) syncGroup(groupKey string) (int, error) {
	groups, err := s.Store.LoadGroups()
	if err != nil {
		return 0, err
	}
	var group *app.AccountGroup
	for i := range groups {
		if groups[i].GroupKey == groupKey {
			group = &groups[i]
			break
		}
	}
	if group == nil {
		return 0, fmt.Errorf("账号组不存在")
	}
	client := s.Cloud
	if s.CloudFactory != nil {
		client = s.CloudFactory(app.Account{AccessKeyID: group.AccessKeyID, AccessKeySecret: group.AccessKeySecret, RegionID: group.RegionID, SiteType: group.SiteType})
	}
	if client == nil {
		return 0, fmt.Errorf("云客户端未配置")
	}
	result, err := inventory.SyncGroup(rctx(), s.Store, *group, client, time.Now(), s.Log.Printf)
	return result.RemoteCount, err
}

func (s *Server) fetchInstances(w http.ResponseWriter, data map[string]any) {
	accessKey, secret, region := stringValue(data["accessKeyId"]), stringValue(data["accessKeySecret"]), stringValue(data["regionId"])
	if accessKey == "" || secret == "" || region == "" {
		s.error(w, 400, "AK、Secret 和区域不能为空")
		return
	}
	if !app.ValidRegionID(region) {
		s.error(w, 400, "地域 ID 格式无效")
		return
	}
	if secret == "********" {
		var err error
		secret, err = s.resolveMaskedAccountSecret(data, accessKey, region)
		if err != nil {
			s.error(w, 400, err.Error())
			return
		}
	}
	var client cloud.Client = cloud.NewRPCService(accessKey, secret, region)
	if s.CloudFactory != nil {
		client = s.CloudFactory(app.Account{AccessKeyID: accessKey, AccessKeySecret: secret, RegionID: region})
	}
	instances, err := client.DescribeInstances(rctx(), region)
	if err != nil {
		s.error(w, 400, err.Error())
		return
	}
	s.json(w, 200, map[string]any{"success": true, "data": instances})
}

func (s *Server) testAccount(w http.ResponseWriter, r *http.Request, data map[string]any) {
	account, _ := data["account"].(map[string]any)
	if account == nil {
		s.error(w, 400, "账号数据不能为空")
		return
	}
	accessKey, secret, region := stringValue(account["AccessKeyId"]), stringValue(account["AccessKeySecret"]), stringValue(account["regionId"])
	if accessKey == "" || secret == "" || region == "" {
		s.error(w, 400, "AK、Secret 和区域不能为空")
		return
	}
	if !app.ValidRegionID(region) {
		s.error(w, 400, "地域 ID 格式无效")
		return
	}
	if secret == "********" {
		var err error
		secret, err = s.resolveMaskedAccountSecret(account, accessKey, region)
		if err != nil {
			s.error(w, 400, err.Error())
			return
		}
	}
	siteType := fallback(stringValue(account["siteType"]), "china")
	if siteType != "china" && siteType != "international" {
		s.error(w, 400, "请选择中国站或国际站")
		return
	}
	var client cloud.Client = cloud.NewRPCService(accessKey, secret, region)
	if s.CloudFactory != nil {
		client = s.CloudFactory(app.Account{AccessKeyID: accessKey, AccessKeySecret: secret, RegionID: region, SiteType: siteType})
	}
	tester, ok := client.(cloud.AccountTester)
	if !ok {
		s.error(w, http.StatusServiceUnavailable, "当前云服务不支持权限检查")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if scoped, ok := client.(*cloud.Service); ok {
		s.json(w, 200, scoped.TestAccountGoal(r.Context(), region, siteType, stringValue(data["goal"])))
		return
	}
	s.json(w, http.StatusOK, tester.TestAccount(r.Context(), region, siteType))
}

func (s *Server) resolveMaskedAccountSecret(account map[string]any, accessKey, region string) (string, error) {
	groups, err := s.Store.LoadGroups()
	if err != nil {
		return "", fmt.Errorf("读取账号凭据失败: %w", err)
	}
	groupKey := stringValue(account["groupKey"])
	for _, group := range groups {
		if group.AccessKeyID != accessKey || !strings.EqualFold(group.RegionID, region) {
			continue
		}
		if groupKey != "" && group.GroupKey != groupKey {
			continue
		}
		if group.AccessKeySecret != "" && group.AccessKeySecret != "********" {
			return group.AccessKeySecret, nil
		}
	}
	return "", fmt.Errorf("AK Secret 已被隐藏，请重新输入完整的 AK Secret")
}

func (s *Server) testNotification(w http.ResponseWriter, action string, data map[string]any) {
	ctx := rctx()
	var err error
	switch action {
	case "send_test_webhook":
		cfg, _ := data["webhook"].(map[string]any)
		settings := s.Store.Settings()
		savedURL := strings.TrimSpace(fallback(settings["notify_wh_url"], ""))
		inURL := savedURL
		if cfg != nil {
			if _, has := cfg["url"]; has && strings.TrimSpace(stringValue(cfg["url"])) != "" {
				inURL = strings.TrimSpace(stringValue(cfg["url"]))
			}
		}
		headersRaw := stringValue(cfg["headers"])
		if headersRaw == "********" {
			if settings["notify_wh_headers"] != "" && inURL != savedURL {
				s.error(w, http.StatusBadRequest, "修改 Webhook 地址后，请重新输入自定义请求头密钥")
				return
			}
			headersRaw, _ = s.Store.OpenSecret(settings["notify_wh_headers"])
		}
		if _, urlErr := app.ValidateOutboundURL(inURL, true); urlErr != nil {
			s.error(w, http.StatusBadRequest, "Webhook 地址无效: "+urlErr.Error())
			return
		}
		evCfg := notify.EventConfig{
			WebhookEnabled: true,
			WebhookPreset:  fallback(stringValue(cfg["preset"]), settings["notify_wh_preset"]),
			WebhookURL:     inURL,
			WebhookMethod:  fallback(stringValue(cfg["method"]), settings["notify_wh_method"]),
			WebhookType:    fallback(stringValue(cfg["request_type"]), settings["notify_wh_request_type"]),
			WebhookHeaders: headersRaw,
			WebhookBody:    fallback(stringValue(cfg["body"]), settings["notify_wh_body"]),
		}
		testEvent := notify.Event{
			Title:     "测试通知",
			Summary:   "ECS 控制台通知通道测试成功",
			Text:      "【ECS 控制台】通知通道测试成功，模板变量解析正常。",
			AccountID: "测试账号",
			Fields:    map[string]string{"traffic": "12.34 GB", "max_traffic": "95%"},
		}
		err = notify.WebhookEvent(ctx, evCfg, testEvent)
	case "send_test_telegram":
		cfg, _ := data["telegram"].(map[string]any)
		settings := s.Store.Settings()
		savedType := normalizeTelegramProxyType(settings["notify_tg_proxy_type"])
		savedURL := strings.TrimSpace(fallback(settings["notify_tg_proxy_url"], ""))
		savedIP := strings.TrimSpace(fallback(settings["notify_tg_proxy_ip"], ""))
		savedPort := strings.TrimSpace(fallback(settings["notify_tg_proxy_port"], ""))
		savedUser := strings.TrimSpace(fallback(settings["notify_tg_proxy_user"], ""))

		proxyType := savedType
		if cfg != nil {
			if rawT := stringValue(cfg["proxy_type"]); rawT != "" {
				proxyType = normalizeTelegramProxyType(rawT)
			}
		}
		proxyURL := fallback(stringValue(cfg["proxy_url"]), savedURL)
		proxyIP := fallback(stringValue(cfg["proxy_ip"]), savedIP)
		proxyPort := fallback(stringValue(cfg["proxy_port"]), savedPort)
		proxyUser := fallback(stringValue(cfg["proxy_user"]), savedUser)
		if cfg != nil {
			if _, has := cfg["proxy_url"]; has {
				proxyURL = strings.TrimSpace(stringValue(cfg["proxy_url"]))
			}
			if _, has := cfg["proxy_ip"]; has {
				proxyIP = strings.TrimSpace(stringValue(cfg["proxy_ip"]))
			}
			if _, has := cfg["proxy_port"]; has {
				proxyPort = strings.TrimSpace(stringValue(cfg["proxy_port"]))
			}
			if _, has := cfg["proxy_user"]; has {
				proxyUser = strings.TrimSpace(stringValue(cfg["proxy_user"]))
			}
		}

		token := stringValue(cfg["token"])
		useStoredToken := (token == "" || token == "********") && settings["notify_tg_token"] != ""
		proxyPass := stringValue(cfg["proxy_pass"])
		useStoredPass := (proxyPass == "" || proxyPass == "********") && settings["notify_tg_proxy_pass"] != ""
		if (useStoredToken || useStoredPass) &&
			(proxyType != savedType || proxyURL != savedURL || proxyIP != savedIP || proxyPort != savedPort || proxyUser != savedUser) {
			s.error(w, http.StatusBadRequest, "修改 Telegram 代理设置后，请重新输入完整的 Bot Token / 代理密码")
			return
		}
		if proxyType == "url" && proxyURL != "" {
			if _, urlErr := app.ValidateOutboundURL(proxyURL, true); urlErr != nil {
				s.error(w, http.StatusBadRequest, "Telegram 反代地址无效: "+urlErr.Error())
				return
			}
		}
		if useStoredToken {
			token, _ = s.Store.OpenSecret(settings["notify_tg_token"])
		}
		if useStoredPass {
			proxyPass, _ = s.Store.OpenSecret(settings["notify_tg_proxy_pass"])
		}
		client, clientErr := notify.NewTelegramClient(token, proxyType, proxyURL, proxyIP, proxyPort, proxyUser, proxyPass)
		if clientErr != nil {
			err = clientErr
		} else {
			err = client.SendMessage(ctx, fallback(stringValue(cfg["chat_id"]), settings["notify_tg_chat_id"]), "ECS 控制台测试消息", nil)
		}
	case "send_test_email":
		settings := s.Store.Settings()
		savedHost := strings.TrimSpace(fallback(settings["notify_host"], ""))
		savedPort := numberString(settings["notify_port"], 465)
		savedUser := strings.TrimSpace(fallback(settings["notify_username"], ""))
		savedSecure := normalizeSMTPSecure(settings["notify_secure"], savedPort)

		host := fallback(stringValue(data["host"]), savedHost)
		port := number(data["port"], savedPort)
		user := fallback(stringValue(data["username"]), savedUser)
		secure := savedSecure
		if _, has := data["secure"]; has {
			secure = normalizeSMTPSecure(stringValue(data["secure"]), port)
		} else if settings["notify_secure"] == "" {
			secure = normalizeSMTPSecure("", port)
		}
		password := stringValue(data["password"])
		useStoredPass := (password == "" || password == "********") && settings["notify_password"] != ""
		if useStoredPass && (host != savedHost || port != savedPort || user != savedUser || secure != savedSecure) {
			s.error(w, http.StatusBadRequest, "修改 SMTP 服务器或账号后，请重新输入邮箱密码")
			return
		}
		if useStoredPass {
			password, _ = s.Store.OpenSecret(settings["notify_password"])
		}
		to := fallback(stringValue(data["email"]), settings["notify_email"])
		err = notify.Email(ctx, host, port, user, password, user, to, "ECS 控制台测试消息", "通知通道测试成功。", secure)
	case "send_test_bark":
		cfg, _ := data["bark"].(map[string]any)
		settings := s.Store.Settings()
		savedURL := normalizeBarkURL(settings["notify_bark_url"])
		savedBasicUser := strings.TrimSpace(fallback(settings["notify_bark_basic_user"], ""))

		rawInURL := fallback(stringValue(cfg["url"]), stringValue(cfg["endpoint"]))
		serverURL := savedURL
		if rawInURL != "" {
			serverURL = normalizeBarkURL(rawInURL)
		}
		basicUser := savedBasicUser
		if cfg != nil {
			if _, has := cfg["basic_user"]; has {
				basicUser = strings.TrimSpace(stringValue(cfg["basic_user"]))
			}
		}
		devKey := stringValue(cfg["device_key"])
		useStoredDevKey := (devKey == "" || devKey == "********") && settings["notify_bark_device_key"] != ""
		basicPass := stringValue(cfg["basic_pass"])
		useStoredBasicPass := (basicPass == "" || basicPass == "********") && settings["notify_bark_basic_pass"] != ""
		if (useStoredDevKey || useStoredBasicPass) && (serverURL != savedURL || basicUser != savedBasicUser) {
			s.error(w, http.StatusBadRequest, "修改 Bark 服务地址或认证账号后，请重新输入完整的密钥/密码")
			return
		}
		if _, urlErr := app.ValidateOutboundURL(serverURL, true); urlErr != nil {
			s.error(w, http.StatusBadRequest, "Bark 服务地址无效: "+urlErr.Error())
			return
		}
		if useStoredDevKey {
			devKey, _ = s.Store.OpenSecret(settings["notify_bark_device_key"])
		}
		if useStoredBasicPass {
			basicPass, _ = s.Store.OpenSecret(settings["notify_bark_basic_pass"])
		}
		group := fallback(stringValue(cfg["group"]), fallback(settings["notify_bark_group"], "ECS控制台"))
		sound := fallback(stringValue(cfg["sound"]), settings["notify_bark_sound"])
		err = notify.Bark(ctx, serverURL, devKey, group, sound, basicUser, basicPass, "ECS 控制台测试通知", "Bark 独立推送通道连接正常。")
	}
	if err != nil {
		s.json(w, 200, map[string]any{"success": false, "message": err.Error()})
		return
	}
	s.json(w, 200, map[string]any{"success": true, "message": "测试消息已发送"})
}

func (s *Server) uploadLogo(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		s.error(w, 400, "Logo 图片大小需小于 2MB")
		return
	}
	f, _, err := r.FormFile("logo")
	if err != nil {
		s.error(w, 400, "Logo 文件无效")
		return
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	typ := http.DetectContentType(buf[:n])
	ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp"}[typ]
	if ext == "" {
		s.error(w, 400, "仅支持 PNG、JPG、WebP 图片")
		return
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		s.error(w, 500, "Logo 读取失败")
		return
	}
	for _, old := range []string{"png", "jpg", "webp"} {
		_ = os.Remove(filepath.Join(s.DataDir, "brand-logo."+old))
	}
	tmp, err := os.CreateTemp(s.DataDir, "brand-logo-*")
	if err != nil {
		s.error(w, 500, "Logo 存储目录不可写")
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err = io.Copy(tmp, f); err != nil {
		tmp.Close()
		s.error(w, 500, "Logo 保存失败")
		return
	}
	tmp.Close()
	target := filepath.Join(s.DataDir, "brand-logo."+ext)
	if err = os.Rename(tmpName, target); err != nil {
		s.error(w, 500, "Logo 保存失败")
		return
	}
	_ = s.Store.SetSetting("app_logo_url", "index.php?action=brand_logo&v="+strconv.FormatInt(time.Now().Unix(), 10))
	s.json(w, 200, map[string]any{"success": true, "url": "index.php?action=brand_logo"})
}

func (s *Server) cookieSecure(r *http.Request) bool {
	return s.CookieSecure || (r != nil && r.TLS != nil) || strings.EqualFold(s.requestScheme(r), "https")
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if id := cookieID(r); id != "" {
		s.Store.DeleteSession(id)
	}
	http.SetCookie(w, &http.Cookie{Name: "ecs_session", Value: "", MaxAge: -1, Path: "/", HttpOnly: true, Secure: s.cookieSecure(r), SameSite: http.SameSiteLaxMode})
	s.json(w, 200, map[string]any{"success": true})
}
func (s *Server) authenticated(r *http.Request) bool { _, ok := s.session(r); return ok }
func (s *Server) passwordLoginEnabled() bool {
	return settingBool(s.Store.GetSetting("password_login_enabled", ""), true)
}
func (s *Server) session(r *http.Request) (string, bool) {
	c, err := r.Cookie("ecs_session")
	if err != nil {
		return "", false
	}
	return s.Store.Session(c.Value)
}
func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	id, csrf := randomToken(32), randomToken(24)
	ip, ua := "", ""
	if r != nil {
		ip = s.remoteIP(r)
		ua = r.UserAgent()
	}
	_ = s.Store.CreateSessionWithMeta(id, csrf, ip, ua, 12*time.Hour)
	http.SetCookie(w, &http.Cookie{Name: "ecs_session", Value: id, Path: "/", HttpOnly: true, Secure: s.cookieSecure(r), SameSite: http.SameSiteLaxMode, MaxAge: 43200})
	w.Header().Set("X-CSRF-Token", csrf)
}
func (s *Server) isLocalOrTrustedProxy(r *http.Request) bool {
	return s.isTrustedProxy(r)
}

func (s *Server) csrfOriginAllowed(r *http.Request, origin string) bool {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	originHost := hostWithoutPort(u.Host)
	if originHost == "" {
		return false
	}
	matchHost := func(candidate string) bool {
		candidate = strings.TrimSpace(candidate)
		return candidate != "" && app.ValidHostHeader(candidate) && strings.EqualFold(originHost, hostWithoutPort(candidate))
	}
	if r != nil {
		if matchHost(s.forwardedHost(r)) || matchHost(r.Host) {
			return true
		}
		if s.isLocalOrTrustedProxy(r) && matchHost(firstForwardedValue(r.Header.Get("X-Forwarded-Host"))) {
			return true
		}
	}
	if cleanPub, pubErr := validatePublicURL(s.Store.GetSetting("public_url", "")); pubErr == nil && cleanPub != "" {
		if pu, pErr := url.Parse(cleanPub); pErr == nil && pu.Host != "" && strings.EqualFold(originHost, hostWithoutPort(pu.Host)) {
			return true
		}
	}
	return false
}

func (s *Server) csrfOK(w http.ResponseWriter, r *http.Request) bool {
	csrf, ok := s.session(r)
	supplied := r.Header.Get("X-CSRF-Token")
	if !ok || csrf == "" || subtle.ConstantTimeCompare([]byte(supplied), []byte(csrf)) != 1 {
		s.error(w, 403, "CSRF token 无效")
		return false
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if !s.csrfOriginAllowed(r, origin) {
			s.error(w, 403, "请求来源不受信任")
			return false
		}
	}
	return true
}
func (s *Server) mutating(a string) bool {
	switch a {
	case "save_insights", "refresh_fx_rate", "set_maintenance", "upload_backup", "discover_regions", "simulate_traffic", "save_config", "upload_logo", "clear_logs", "logout", "create_ecs", "consume_ecs_create_task", "fetch_instances", "test_account", "preview_ecs_create", "get_bill_details", "get_vnc_url", "get_ecs_disk_options", "control_instance", "reboot_instance", "modify_bandwidth", "restore_throttled_bandwidth", "recover_soft_breaker", "delete_instance", "replace_instance_ip", "refresh_account", "sync_account_group", "sync_instances", "restore_schedule_block", "send_test_email", "send_test_telegram", "send_test_webhook", "send_test_bark", "passkey_register_start", "passkey_register_finish", "rename_passkey", "delete_passkey", "create_backup", "restore_backup", "preview_backup", "create_probe_token", "set_probe_mode", "delete_probe", "calibrate_probe", "save_spot_template", "delete_spot_template", "trigger_spot_rebuild", "save_rotation_group", "delete_rotation_group", "switch_rotation_group", "balance_rotation_group", "budget_rotation_group", "probe_rotation_health", "rotation_wizard_preflight", "apply_rotation_wizard", "refresh_billing", "scan_orphan_resources", "cleanup_orphan_resource", "test_dns_connection", "verify_dns_record", "batch_instance_action", "create_api_key", "revoke_api_key", "revoke_session", "revoke_other_sessions", "start_eip_replace", "rollback_eip_replace", "retry_eip_replace", "release_old_eip", "save_keepalive", "delete_keepalive", "set_preferred_stop_mode", "reorder_instances", "save_dns_record", "bind_dns_record", "delete_dns_record", "reorder_dns_records", "sync_dns_record", "sync_all_dns_records", "run_monitor_now", "get_account_assets", "estimate_ecs_price", "get_spot_price_radar", "get_security_group_rules", "add_security_group_rule", "revoke_security_group_rule", "modify_instance_attr", "set_auto_release_time", "list_instance_snapshots", "create_temp_snapshot", "reset_disk_snapshot", "replace_system_disk", "cloud_assistant_status", "cloud_assistant_exec", "get_instance_metrics", "simulate_budget_rotation", "batch_test_accounts", "save_logo_preset", "save_instance_label", "batch_label_instances", "save_account_group_label",
		"open_cdt_service", "sync_swas_instances", "control_swas_instance", "save_swas_guard", "add_swas_firewall", "delete_swas_firewall",
		"modify_instance_spec", "resize_instance_disk", "create_key_pair", "import_key_pair", "attach_key_pair", "detach_key_pair",
		"create_custom_image", "copy_custom_image", "delete_custom_image", "save_account_v4_policy",
		"save_stock_watch", "delete_stock_watch", "check_stock_watch_now", "audit_ram_access_keys", "batch_import_accounts":
		return true
	}
	return false
}
func (s *Server) json(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func (s *Server) error(w http.ResponseWriter, status int, message string) {
	safe := app.RedactLogMessage(message)
	s.json(w, status, map[string]any{"success": false, "error": safe, "message": safe})
}
func (s *Server) cloudUnavailable(w http.ResponseWriter) {
	s.error(w, 503, "云客户端未配置，请设置阿里云凭据后重试")
}

func (s *Server) dispatchEvent(ctx context.Context, event notify.Event) {
	_ = s.helperWorker().Dispatch(ctx, event)
}

func accountDisplay(account app.Account) string {
	remark := strings.TrimSpace(account.Remark)
	custom := strings.TrimSpace(account.CustomName)
	if custom != "" {
		if remark != "" && !strings.EqualFold(remark, custom) {
			return remark + " / " + custom
		}
		return custom
	}
	if remark != "" {
		return remark
	}
	if display := account.DisplayName(); display != "" {
		return display
	}
	return maskKey(account.AccessKeyID)
}

func (s *Server) saveSecretField(key string, data map[string]any, field string) error {
	value, present := data[field]
	if !present {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("密钥字段格式无效")
	}
	return s.saveSecret(key, text)
}

func (s *Server) saveSecret(key, value string) error {
	if value == "********" {
		return nil
	}
	sealed, err := s.Store.Seal(value)
	if err != nil {
		return err
	}
	return s.Store.SetSetting(key, sealed)
}
func masked(value string) string {
	if value == "" {
		return ""
	}
	return "********"
}
func notificationSettings(m map[string]string) map[string]any {
	smtpPort := numberString(m["notify_port"], 465)
	return map[string]any{
		"email_enabled": settingBool(m["notify_email_enabled"], true),
		"email":         m["notify_email"], "host": m["notify_host"], "port": smtpPort,
		"username": m["notify_username"], "password": masked(m["notify_password"]), "secure": normalizeSMTPSecure(m["notify_secure"], smtpPort),
		"daily_enabled": settingBool(m["notify_daily_enabled"], false), "daily_time": fallback(m["notify_daily_time"], "00:00"),
		"telegram": map[string]any{
			"enabled": settingBool(m["notify_tg_enabled"], false), "control": settingBool(m["notify_tg_control"], true), "token": masked(m["notify_tg_token"]),
			"chat_id": m["notify_tg_chat_id"], "proxy_type": normalizeTelegramProxyType(m["notify_tg_proxy_type"]),
			"proxy_url": m["notify_tg_proxy_url"], "proxy_ip": m["notify_tg_proxy_ip"], "proxy_port": m["notify_tg_proxy_port"],
			"proxy_user": m["notify_tg_proxy_user"], "proxy_pass": masked(m["notify_tg_proxy_pass"]),
			"allowed_user_ids": m["notify_tg_allowed_user_ids"], "confirm_ttl": numberString(m["notify_tg_confirm_ttl"], 60),
		},
		"webhook": map[string]any{
			"enabled": settingBool(m["notify_wh_enabled"], false),
			"preset":  fallback(m["notify_wh_preset"], "custom"),
			"url":     m["notify_wh_url"], "method": fallback(m["notify_wh_method"], "POST"),
			"request_type": fallback(m["notify_wh_request_type"], "JSON"),
			"headers":      masked(m["notify_wh_headers"]), "body": m["notify_wh_body"],
		},
		"bark": map[string]any{
			"enabled":    settingBool(m["notify_bark_enabled"], false),
			"url":        fallback(m["notify_bark_url"], "https://api.day.app"),
			"device_key": masked(m["notify_bark_device_key"]),
			"group":      fallback(m["notify_bark_group"], "ECS控制台"),
			"sound":      m["notify_bark_sound"],
			"basic_user": m["notify_bark_basic_user"],
			"basic_pass": masked(m["notify_bark_basic_pass"]),
		},
	}
}

func validBrandLogoURL(raw string) bool {
	v := strings.TrimSpace(raw)
	if v == "" {
		return true
	}
	if len(v) > 512 || strings.ContainsAny(v, " \t\r\n\\\"'<>") || strings.Contains(v, "..") || strings.HasPrefix(v, "//") {
		return false
	}
	if strings.HasPrefix(strings.ToLower(v), "https://") {
		u, err := app.ValidateOutboundURL(v, false)
		if err != nil || u == nil || u.User != nil {
			return false
		}
		return true
	}
	rel := strings.TrimPrefix(v, "/")
	if rel == "index.php?action=brand_logo" || strings.HasPrefix(rel, "index.php?action=brand_logo&") {
		if strings.Contains(rel, "#") {
			return false
		}
		_, err := url.ParseRequestURI("/" + rel)
		return err == nil
	}
	if strings.HasPrefix(rel, "static/") && len(rel) > len("static/") {
		if strings.ContainsAny(rel, "?#:") {
			return false
		}
		return true
	}
	return false
}

// settingBool accepts both the current 0/1 representation and values written
// by older builds that persisted JavaScript booleans as "true"/"false".
func settingBool(value string, defaultValue bool) bool {
	if strings.TrimSpace(value) == "" {
		return defaultValue
	}
	return truthy(value)
}
func readJSON(r *http.Request) (map[string]any, error) {
	if r.Body == nil {
		return map[string]any{}, nil
	}
	var data map[string]any
	err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&data)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("请求 JSON 无效")
	}
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}
func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func generatePassword() string { return randomToken(12) + "Aa1!" }
func loginUser(osKey string) string {
	if strings.HasPrefix(strings.ToLower(osKey), "windows") {
		return "Administrator"
	}
	return "root"
}

func loginPortForOS(osKey string) int {
	if strings.HasPrefix(strings.ToLower(osKey), "windows") {
		return 3389
	}
	return 22
}

func normalizeArchitecture(value string) string {
	value = strings.ToLower(value)
	if strings.Contains(value, "arm") || strings.Contains(value, "aarch64") {
		return "arm64"
	}
	if strings.Contains(value, "x86") || strings.Contains(value, "amd64") || strings.Contains(value, "i386") {
		return "x86_64"
	}
	return ""
}

func firstMapString(items []map[string]any, keys ...string) string {
	for _, item := range items {
		for _, key := range keys {
			if value := stringValue(item[key]); value != "" && value != "<nil>" {
				return value
			}
		}
	}
	return ""
}

func containsMapValue(items []map[string]any, expected string, keys ...string) bool {
	for _, item := range items {
		for _, key := range keys {
			if stringValue(item[key]) == expected {
				return true
			}
		}
	}
	return false
}

func selectDiskOption(options []map[string]any, requested string) map[string]any {
	for _, option := range options {
		if stringValue(option["value"]) == requested {
			return option
		}
	}
	return options[0]
}

func osInfo(key string) (string, string) {
	switch key {
	case "ubuntu_22":
		return "Ubuntu 22.04 LTS", "ubuntu_22_04_x64_20G_alibase_20240108.vhd"
	case "ubuntu_24":
		return "Ubuntu 24.04 LTS", "ubuntu_24_04_x64_20G_alibase_20240528.vhd"
	case "alibaba_cloud_linux_3":
		return "Alibaba Cloud Linux 3", "aliyun_3_x64_20G_alibase_20240528.vhd"
	case "centos_stream_9":
		return "CentOS Stream 9", "centos_stream_9_x64_20G_alibase_20240219.vhd"
	case "windows_2022":
		return "Windows Server 2022", "win2022_21H2_x64_dtc_zh-cn_40G_alibase_20240119.vhd"
	default:
		return "Debian 12", "debian_12_0_x64_20G_alibase_20240228.vhd"
	}
}
func maskAccessKey(value string) string {
	if len(value) <= 7 {
		return value
	}
	return value[:7] + "***"
}
func cookieID(r *http.Request) string {
	c, err := r.Cookie("ecs_session")
	if err != nil {
		return ""
	}
	return c.Value
}
func rawRemoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
func expectedOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func sameOriginHost(origin, expected string) bool {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if strings.Contains(expected, "://") {
		exp, expErr := url.Parse(strings.TrimSpace(expected))
		if expErr != nil || exp.Scheme == "" || exp.Host == "" {
			return false
		}
		return strings.EqualFold(u.Scheme, exp.Scheme) && strings.EqualFold(u.Host, exp.Host)
	}
	return strings.EqualFold(u.Host, strings.TrimSpace(expected))
}
func number(v any, fallback int) int {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return fallback
		}
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case int32:
		return int(n)
	case uint:
		return int(n)
	case uint64:
		return int(n)
	case string:
		i, e := strconv.Atoi(n)
		if e == nil {
			return i
		}
	}
	return fallback
}
func maxInt(value, minimum int) int {
	if value < minimum {
		return minimum
	}
	return value
}
func numberString(v string, fallback int) int {
	if i, e := strconv.Atoi(v); e == nil {
		return i
	}
	return fallback
}
func numberFloat(v any) float64 {
	var out float64
	switch value := v.(type) {
	case float64:
		out = value
	case float32:
		out = float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case json.Number:
		parsed, err := value.Float64()
		if err != nil {
			return 0
		}
		out = parsed
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return 0
		}
		out = parsed
	default:
		return 0
	}
	if math.IsNaN(out) || math.IsInf(out, 0) {
		return 0
	}
	return out
}
func mapPercent(used, total float64) float64 {
	if total <= 0 {
		return 0
	}
	return used / total * 100
}
func maxFloat(value, floor float64) float64 {
	if value < floor {
		return floor
	}
	return value
}
func stringValue(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return fmt.Sprint(v)
}
func fallback(v, f string) string {
	if v == "" || v == "<nil>" {
		return f
	}
	return v
}
func bool01(v any) string {
	if truthy(v) {
		return "1"
	}
	return "0"
}
func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x == "1" || strings.EqualFold(x, "true")
	}
	return false
}
func stringOrMap(m map[string]any, k, f string) string { v := stringValue(m[k]); return fallback(v, f) }
func rctx() context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	// Callers historically receive only a Context, so arrange cancellation at
	// the deadline rather than leaking the timer indefinitely.
	time.AfterFunc(45*time.Second, cancel)
	return ctx
}

func diskOptionsFor(r *http.Request, c cloud.PreflightClient, region, zone, kind, spot string) ([]map[string]any, error) {
	if p, ok := c.(cloud.SpotPreflightClient); ok && (spot == "SpotAsPriceGo" || spot == "SpotWithPriceLimit") {
		return p.GetSystemDiskOptionsWithSpot(r.Context(), region, zone, kind, spot)
	}
	return c.GetSystemDiskOptions(r.Context(), region, zone, kind)
}
