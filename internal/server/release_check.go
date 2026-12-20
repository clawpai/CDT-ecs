package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

const (
	defaultGHCRBaseURL      = "https://ghcr.io"
	defaultGitHubAPIBaseURL = "https://api.github.com"
	defaultImageRepo        = "clawpai/cdt-ecs"
	defaultGitHubRepo       = "clawpai/CDT-ecs"
	defaultImageRef         = "ghcr.io/clawpai/cdt-ecs:latest"
	defaultContainerPageURL = "https://github.com/clawpai/CDT-ecs/pkgs/container/cdt-ecs"

	releaseCacheTTL      = 6 * time.Hour
	releaseErrorCacheTTL = 15 * time.Minute
	releaseForceCooldown = 60 * time.Second
)

var (
	safeVolumeNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	safeImageRefRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,255}$`)
	ghcrRepoRe       = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(?:/[a-z0-9][a-z0-9._-]*)+$`)
	ociTagRe         = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
)

func safeImageRef(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || !safeImageRefRe.MatchString(s) || strings.Contains(s, "..") || strings.Count(s, "@") > 1 {
		return ""
	}
	if at := strings.IndexByte(s, '@'); at >= 0 {
		digest := s[at+1:]
		algo, hexPart, ok := strings.Cut(digest, ":")
		if !ok || algo == "" || len(hexPart) < 32 {
			return ""
		}
		for i := 0; i < len(algo); i++ {
			c := algo[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.') {
				return ""
			}
		}
		for i := 0; i < len(hexPart); i++ {
			c := hexPart[i]
			if !((c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') || (c >= '0' && c <= '9')) {
				return ""
			}
		}
	}
	return s
}

func unescapeMountInfoPath(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) &&
			s[i+1] >= '0' && s[i+1] <= '7' &&
			s[i+2] >= '0' && s[i+2] <= '7' &&
			s[i+3] >= '0' && s[i+3] <= '7' {
			val := (s[i+1]-'0')*64 + (s[i+2]-'0')*8 + (s[i+3] - '0')
			b.WriteByte(val)
			i += 3
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func mountPointCovers(mountPoint, target string) bool {
	mp := filepath.Clean(mountPoint)
	tgt := filepath.Clean(target)
	if mp == "/" {
		return true
	}
	return tgt == mp || strings.HasPrefix(tgt, mp+"/")
}

func parseGHCRImage(image string) (repo string, targetTag string, isGHCR bool) {
	trimmed := strings.TrimSpace(image)
	if trimmed == "" {
		return defaultImageRepo, "latest", true
	}
	if at := strings.IndexByte(trimmed, '@'); at >= 0 {
		trimmed = trimmed[:at]
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "ghcr.io/") {
		return "", "", false
	}
	rest := trimmed[len("ghcr.io/"):]
	tag := "latest"
	if colon := strings.LastIndexByte(rest, ':'); colon >= 0 {
		if slash := strings.LastIndexByte(rest, '/'); colon > slash {
			candTag := rest[colon+1:]
			rest = rest[:colon]
			if ociTagRe.MatchString(candTag) {
				tag = candTag
			}
		}
	}
	repo = strings.ToLower(strings.Trim(rest, "/"))
	if !ghcrRepoRe.MatchString(repo) {
		return "", "", false
	}
	return repo, tag, true
}

func containerPageURLForImage(image string) string {
	repo, _, isGHCR := parseGHCRImage(image)
	if !isGHCR || repo == "" || repo == defaultImageRepo {
		return defaultContainerPageURL
	}
	if parts := strings.Split(repo, "/"); len(parts) == 2 {
		return fmt.Sprintf("https://github.com/%s/pkgs/container/%s", parts[0], parts[1])
	}
	return defaultContainerPageURL
}

type UpgradeCommandOption struct {
	Mode        string `json:"mode"`
	Title       string `json:"title"`
	Command     string `json:"command"`
	Note        string `json:"note"`
	Recommended bool   `json:"recommended"`
}

type DeploymentInfo struct {
	Mode             string                 `json:"mode"`
	Label            string                 `json:"label"`
	InContainer      bool                   `json:"inContainer"`
	DataMounted      bool                   `json:"dataMounted"`
	DataMountType    string                 `json:"dataMountType"`
	VolumeName       string                 `json:"volumeName,omitempty"`
	Evidence         string                 `json:"evidence"`
	Image            string                 `json:"image"`
	ContainerPageURL string                 `json:"containerPageUrl"`
	Commands         []UpgradeCommandOption `json:"commands"`
}

type ReleaseStatus struct {
	Checked          bool   `json:"checked"`
	CheckedAt        int64  `json:"checkedAt"`
	UpdateAvailable  bool   `json:"updateAvailable"`
	LocalDev         bool   `json:"localDev"`
	CurrentVersion   string `json:"currentVersion"`
	CurrentCommit    string `json:"currentCommit"`
	LatestVersion    string `json:"latestVersion"`
	LatestCommit     string `json:"latestCommit"`
	LatestDigest     string `json:"latestDigest,omitempty"`
	PublishedAt      string `json:"publishedAt,omitempty"`
	Summary          string `json:"summary,omitempty"`
	ContainerPageURL string `json:"containerPageUrl"`
	Image            string `json:"image"`
	Source           string `json:"source"`
	Error            string `json:"error,omitempty"`
}

type deployEnvProbe struct {
	getenv     func(string) string
	fileExists func(string) bool
	readFile   func(string) ([]byte, error)
	getwd      func() (string, error)
}

func defaultDeployEnvProbe() deployEnvProbe {
	return deployEnvProbe{
		getenv: os.Getenv,
		fileExists: func(p string) bool {
			_, err := os.Stat(p)
			return err == nil
		},
		readFile: os.ReadFile,
		getwd:    os.Getwd,
	}
}

func detectDeployment(dataDir string) DeploymentInfo {
	return detectDeploymentWith(dataDir, defaultDeployEnvProbe())
}

func detectDeploymentWith(dataDir string, p deployEnvProbe) DeploymentInfo {
	cleanDataDir := filepath.Clean(strings.TrimSpace(dataDir))
	if cleanDataDir == "" || cleanDataDir == "." {
		cleanDataDir = "/var/lib/ecs-controller"
	}
	image := safeImageRef(strings.TrimSpace(p.getenv("ECS_IMAGE")))
	if image == "" {
		image = defaultImageRef
	}

	inContainer := false
	hasDockerEnv := p.fileExists("/.dockerenv")
	hasPodmanEnv := p.fileExists("/run/.containerenv")
	hasEntrypoint := p.fileExists("/entrypoint-go.sh")
	hasK8s := strings.TrimSpace(p.getenv("KUBERNETES_SERVICE_HOST")) != ""

	cgroupText := ""
	if raw, err := p.readFile("/proc/1/cgroup"); err == nil {
		cgroupText = strings.ToLower(string(raw))
	}
	if hasDockerEnv || hasPodmanEnv || hasK8s || hasEntrypoint ||
		strings.Contains(cgroupText, "docker") ||
		strings.Contains(cgroupText, "containerd") ||
		strings.Contains(cgroupText, "kubepods") ||
		strings.Contains(cgroupText, "libpod") {
		inContainer = true
	}

	dataMounted := !inContainer
	dataMountType := "host_fs"
	volumeName := ""
	hasMigrationMount := false
	composeVolumeHint := false

	if inContainer {
		dataMountType = "unknown"
		if raw, err := p.readFile("/proc/self/mountinfo"); err == nil {
			dataMountType = "ephemeral"
			dataMounted = false
			bestMountPoint := ""
			bestMountRoot := ""
			bestFSType := ""
			for _, line := range strings.Split(string(raw), "\n") {
				fields := strings.Fields(line)
				if len(fields) < 5 {
					continue
				}
				mountRoot := unescapeMountInfoPath(fields[3])
				mountPoint := filepath.Clean(unescapeMountInfoPath(fields[4]))
				fsType := ""
				for idx := 5; idx < len(fields); idx++ {
					if fields[idx] == "-" && idx+1 < len(fields) {
						fsType = strings.ToLower(fields[idx+1])
						break
					}
				}
				if mountPoint == "/migration-data" {
					hasMigrationMount = true
				}
				if mountPointCovers(mountPoint, cleanDataDir) && len(mountPoint) >= len(bestMountPoint) {
					bestMountPoint = mountPoint
					bestMountRoot = mountRoot
					bestFSType = fsType
				}
			}
			if bestMountPoint != "" && bestMountPoint != "/" && bestFSType != "tmpfs" && bestFSType != "ramfs" {
				dataMounted = true
				if idx := strings.Index(bestMountRoot, "/docker/volumes/"); idx >= 0 {
					rest := bestMountRoot[idx+len("/docker/volumes/"):]
					if slash := strings.IndexByte(rest, '/'); slash > 0 {
						cand := rest[:slash]
						if safeVolumeNameRe.MatchString(cand) {
							volumeName = cand
							dataMountType = "named_volume"
							if strings.Contains(cand, "_controller_data") {
								composeVolumeHint = true
							}
						}
					}
				}
				if dataMountType != "named_volume" {
					dataMountType = "bind_mount"
				}
			}
		}
	}

	hasDockerEmbeddedDNS := false
	if raw, err := p.readFile("/etc/resolv.conf"); err == nil {
		if strings.Contains(string(raw), "127.0.0.11") {
			hasDockerEmbeddedDNS = true
		}
	}

	explicitMode := strings.ToLower(strings.TrimSpace(p.getenv("ECS_DEPLOY_MODE")))
	mode := ""
	evidence := ""

	switch explicitMode {
	case "docker-compose", "docker_compose", "compose":
		mode = "docker_compose"
		evidence = "通过环境变量 ECS_DEPLOY_MODE 识别为 Docker Compose 部署"
	case "deploy-script", "deploy_script", "deploy.sh":
		mode = "deploy_script"
		evidence = "通过环境变量 ECS_DEPLOY_MODE 识别为 Git 仓库 ./deploy.sh 部署"
	case "docker-run", "docker_run", "docker":
		mode = "docker_run"
		evidence = "通过环境变量 ECS_DEPLOY_MODE 识别为 Docker 单容器部署"
	case "podman":
		mode = "podman"
		evidence = "通过环境变量 ECS_DEPLOY_MODE 识别为 Podman 容器部署"
	case "kubernetes", "k8s":
		mode = "kubernetes"
		evidence = "通过环境变量 ECS_DEPLOY_MODE 识别为 Kubernetes 集群部署"
	case "systemd":
		mode = "systemd"
		evidence = "通过环境变量 ECS_DEPLOY_MODE 识别为宿主机 Systemd 服务部署"
	case "source", "binary":
		mode = "source"
		evidence = "通过环境变量 ECS_DEPLOY_MODE 识别为宿主机源码/二进制运行"
	}

	if mode == "" {
		switch {
		case hasK8s:
			mode = "kubernetes"
			evidence = "检测到 Kubernetes 服务环境变量 (KUBERNETES_SERVICE_HOST)"
		case hasPodmanEnv && !hasDockerEnv:
			mode = "podman"
			evidence = "检测到 Podman 容器标识 (/run/.containerenv)"
		case inContainer:
			if hasMigrationMount || composeVolumeHint || hasDockerEmbeddedDNS {
				mode = "docker_compose"
				var reasons []string
				reasons = append(reasons, "Docker 容器环境")
				if composeVolumeHint {
					reasons = append(reasons, "Compose 命名持久化卷")
				} else if dataMounted {
					reasons = append(reasons, "持久化存储挂载")
				}
				if hasMigrationMount {
					reasons = append(reasons, "标准 Compose 迁移挂载")
				} else if hasDockerEmbeddedDNS {
					reasons = append(reasons, "Compose 内嵌网络 DNS")
				}
				evidence = "自动识别：" + strings.Join(reasons, " + ")
			} else {
				mode = "docker_run"
				evidence = "自动识别：Docker 单容器环境（未检测到 Compose 专属网络或挂载特征）"
			}
		case strings.TrimSpace(p.getenv("INVOCATION_ID")) != "":
			mode = "systemd"
			evidence = "自动识别：宿主机非容器环境 + Systemd 服务上下文 (INVOCATION_ID)"
		default:
			mode = "source"
			if cwd, err := p.getwd(); err == nil && p.fileExists(filepath.Join(cwd, ".git")) {
				evidence = "自动识别：宿主机本地 Git 源码目录运行"
			} else {
				evidence = "自动识别：宿主机非容器二进制直接运行"
			}
		}
	}

	if inContainer && dataMountType == "ephemeral" {
		evidence += "（⚠️ 警告：未检测到数据卷持久化挂载，重建容器前请务必先导出加密备份）"
	}

	labels := map[string]string{
		"docker_compose": "Docker Compose 容器部署",
		"deploy_script":  "Git 仓库 ./deploy.sh 部署",
		"docker_run":     "Docker 单容器 (docker run)",
		"podman":         "Podman 容器部署",
		"kubernetes":     "Kubernetes 集群部署",
		"systemd":        "宿主机 Systemd 服务",
		"source":         "宿主机源码 / 二进制运行",
	}

	volForRun := "controller_data"
	if volumeName != "" {
		volForRun = volumeName
	}

	allCmds := []UpgradeCommandOption{
		{
			Mode:    "docker_compose",
			Title:   "Docker Compose 无损升级",
			Command: "docker compose pull && docker compose up -d && docker image prune -f",
			Note:    "在 docker-compose.yml 所在目录执行。先拉取最新镜像再原地重建，停机时间 < 2 秒，100% 保留持久化数据卷（切勿执行 down -v）。",
		},
		{
			Mode:    "deploy_script",
			Title:   "Git 仓库 ./deploy.sh 一键升级",
			Command: "git pull --ff-only && ./deploy.sh",
			Note:    "在克隆的 CDT-ecs 仓库目录执行，自动拉取 GHCR 预构建多架构镜像、保留项目数据卷并校验健康状态（本地源码编译请改用 ./deploy.sh --build）。",
		},
		{
			Mode:  "docker_run",
			Title: "Docker 单容器 (docker run) / NAS 面板升级",
			Command: fmt.Sprintf(`docker pull %s && \
docker stop ecs-controller && docker rm ecs-controller && \
docker run -d --name ecs-controller --restart unless-stopped \
  -p 43211:8080 \
  -v %s:/var/lib/ecs-controller \
  -e TZ=Asia/Shanghai \
  --security-opt no-new-privileges=true \
  %s && \
docker image prune -f`, image, volForRun, image),
			Note: "若你修改过映射端口（-p）、挂载卷/绑定目录（-v）或环境变量（如 ECS_COOKIE_SECURE），请务必保持与原启动参数一致。群晖 / 飞牛 / 1Panel / Portainer 等图形面板可直接拉取 latest 镜像并原地重建容器。",
		},
		{
			Mode:    "podman",
			Title:   "Podman 容器无损升级",
			Command: fmt.Sprintf("podman pull %s && podman compose up -d", image),
			Note:    "若使用独立 podman run 启动，请停止移除旧容器后保持原 -v 数据卷参数重新运行新镜像。",
		},
		{
			Mode:    "kubernetes",
			Title:   "Kubernetes 滚动升级",
			Command: "kubectl rollout restart deployment/ecs-controller && kubectl rollout status deployment/ecs-controller",
			Note:    "请确保 Deployment 已配置 imagePullPolicy: Always 且将持久化 PVC 挂载到 /var/lib/ecs-controller。",
		},
		{
			Mode:    "systemd",
			Title:   "宿主机 Systemd / Go 源码升级",
			Command: "git pull --ff-only && go build -trimpath -o ecs-controller ./cmd/ecs-controller && sudo systemctl restart ecs-controller",
			Note:    "保持原 ECS_DATA_DIR 环境变量指向持久化数据目录，服务重启后自动平滑迁移 SQLite 表结构。",
		},
	}

	// Put the auto-detected mode first and flag it as Recommended.
	ordered := make([]UpgradeCommandOption, 0, len(allCmds))
	matchMode := mode
	if matchMode == "source" {
		matchMode = "systemd"
	}
	for _, c := range allCmds {
		if c.Mode == matchMode {
			c.Recommended = true
			ordered = append(ordered, c)
		}
	}
	for _, c := range allCmds {
		if c.Mode != matchMode {
			ordered = append(ordered, c)
		}
	}

	return DeploymentInfo{
		Mode:             mode,
		Label:            fallback(labels[mode], "Docker 容器部署"),
		InContainer:      inContainer,
		DataMounted:      dataMounted,
		DataMountType:    dataMountType,
		VolumeName:       volumeName,
		Evidence:         evidence,
		Image:            image,
		ContainerPageURL: containerPageURLForImage(image),
		Commands:         ordered,
	}
}

func (s *Server) ghcrBase() string {
	if s != nil && s.ReleaseGHCRBaseURL != "" {
		return strings.TrimRight(s.ReleaseGHCRBaseURL, "/")
	}
	return defaultGHCRBaseURL
}

func (s *Server) githubAPIBase() string {
	if s != nil && s.ReleaseGitHubAPIBaseURL != "" {
		return strings.TrimRight(s.ReleaseGitHubAPIBaseURL, "/")
	}
	return defaultGitHubAPIBaseURL
}

func (s *Server) releaseHTTPClient() *http.Client {
	if s != nil && s.ReleaseHTTPClient != nil {
		return s.ReleaseHTTPClient
	}
	return app.NewSafeHTTPClient(6*time.Second, false)
}

func normalizeCurrentImageTag(version, commit string) (tag string, shortSHA string, localDev bool) {
	v := strings.TrimSpace(version)
	c := strings.TrimSpace(commit)
	if (v == "" || v == "dev") && (c == "" || c == "dev") {
		return "", "", true
	}
	if len(c) >= 8 && c != "dev" {
		shortSHA = strings.ToLower(c[:8])
	} else if strings.HasPrefix(strings.ToLower(v), "sha-") && len(v) >= 12 {
		shortSHA = strings.ToLower(v[4:12])
	}
	if strings.HasPrefix(v, "v") && len(v) > 1 {
		return v, shortSHA, false
	}
	if shortSHA != "" {
		return "sha-" + shortSHA, shortSHA, false
	}
	if v != "" && v != "dev" {
		return v, "", false
	}
	return "", "", true
}

func (s *Server) getReleaseStatus(ctx context.Context, fetchNow, force bool) ReleaseStatus {
	curVer := fallback(app.Version, "dev")
	curCommit := fallback(app.Commit, "dev")
	curTag, curShort, localDev := normalizeCurrentImageTag(curVer, curCommit)
	image := safeImageRef(strings.TrimSpace(os.Getenv("ECS_IMAGE")))
	if image == "" {
		image = defaultImageRef
	}

	base := ReleaseStatus{
		Checked:          false,
		LocalDev:         localDev,
		CurrentVersion:   curVer,
		CurrentCommit:    curCommit,
		ContainerPageURL: containerPageURLForImage(image),
		Image:            image,
		Source:           "none",
	}
	if strings.TrimSpace(os.Getenv("ECS_DISABLE_RELEASE_CHECK")) == "1" {
		return base
	}

	now := time.Now()
	s.releaseMu.Lock()
	cached := s.releaseCache
	cachedAt := s.releaseCacheAt
	lastForce := s.releaseForceAt
	s.releaseMu.Unlock()

	if cached != nil {
		ttl := releaseCacheTTL
		if cached.Error != "" {
			ttl = releaseErrorCacheTTL
		}
		if !force && now.Sub(cachedAt) < ttl {
			return *cached
		}
		if force && now.Sub(lastForce) < releaseForceCooldown {
			return *cached
		}
	}
	if !fetchNow {
		if cached != nil {
			return *cached
		}
		return base
	}

	res := s.fetchReleaseStatus(ctx, curVer, curCommit, curTag, curShort, localDev, image)
	s.releaseMu.Lock()
	s.releaseCache = &res
	s.releaseCacheAt = now
	if force {
		s.releaseForceAt = now
	}
	s.releaseMu.Unlock()
	return res
}

func (s *Server) fetchReleaseStatus(ctx context.Context, curVer, curCommit, curTag, curShort string, localDev bool, image string) ReleaseStatus {
	res := ReleaseStatus{
		Checked:          true,
		CheckedAt:        time.Now().Unix(),
		LocalDev:         localDev,
		CurrentVersion:   curVer,
		CurrentCommit:    curCommit,
		ContainerPageURL: containerPageURLForImage(image),
		Image:            image,
		Source:           "none",
	}

	client := s.releaseHTTPClient()
	var errs []string

	// Channel 1: GHCR OCI Registry v2 manifest digest check (zero GitHub API rate-limit!).
	// Skip cleanly when ECS_IMAGE points at a non-GHCR custom registry.
	ghcrVerified := false
	ghcrHasUpdate := false
	if ghcrRepo, targetTag, isGHCR := parseGHCRImage(image); isGHCR {
		latestDigest, currentDigest, ghcrErr := s.queryGHCRDigests(ctx, client, ghcrRepo, targetTag, curTag)
		if ghcrErr == nil && latestDigest != "" {
			res.LatestDigest = latestDigest
			res.Source = "ghcr"
			if currentDigest != "" {
				ghcrVerified = true
				ghcrHasUpdate = latestDigest != currentDigest
			}
		} else if ghcrErr != nil {
			errs = append(errs, "GHCR: "+ghcrErr.Error())
		}
	}

	// Channel 2: GitHub Actions latest successful "CI & Docker Image" run on main (provides sha tag + Chinese changelog).
	latestSHA, publishedAt, summary, ghErr := s.queryLatestContainerCIRun(ctx, client)
	if ghErr == nil && len(latestSHA) >= 8 {
		res.LatestCommit = latestSHA
		res.LatestVersion = "sha-" + strings.ToLower(latestSHA[:8])
		res.PublishedAt = publishedAt
		res.Summary = summary
		if res.Source == "ghcr" {
			res.Source = "ghcr+github"
		} else {
			res.Source = "github"
		}
	} else if ghErr != nil {
		errs = append(errs, "GitHub: "+ghErr.Error())
	}

	if res.Source == "none" {
		res.Error = "暂时无法连接 GitHub 容器仓库（网络受限或超时），请稍后重试"
		if len(errs) > 0 {
			res.Error = "暂时无法连接 GitHub 容器仓库：" + errs[0]
		}
		return res
	}

	if localDev {
		res.UpdateAvailable = false
		return res
	}

	if ghcrVerified {
		res.UpdateAvailable = ghcrHasUpdate
		// If GHCR says latest == current, align LatestVersion with current tag if CI run is still ahead/unbuilt.
		if !ghcrHasUpdate && curTag != "" && res.LatestVersion != curTag {
			res.LatestVersion = curTag
		}
		return res
	}

	// Fallback when current tag wasn't found on GHCR (e.g. local custom build from a known commit SHA).
	if len(res.LatestCommit) >= 8 && curShort != "" {
		res.UpdateAvailable = !strings.HasPrefix(strings.ToLower(res.LatestCommit), curShort)
	}
	return res
}

func (s *Server) queryGHCRDigests(ctx context.Context, client *http.Client, imageRepo, targetTag, currentTag string) (latestDigest, currentDigest string, err error) {
	if imageRepo == "" {
		imageRepo = defaultImageRepo
	}
	if targetTag == "" {
		targetTag = "latest"
	}
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	tokReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, s.ghcrBase()+"/token?scope=repository:"+imageRepo+":pull", nil)
	if err != nil {
		return "", "", err
	}
	tokReq.Header.Set("User-Agent", "cdt-ecs-release-check")
	tokResp, err := client.Do(tokReq)
	if err != nil {
		return "", "", err
	}
	defer tokResp.Body.Close()
	if tokResp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("token status %d", tokResp.StatusCode)
	}
	var tokBody struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(io.LimitReader(tokResp.Body, 1<<20)).Decode(&tokBody); err != nil || tokBody.Token == "" {
		return "", "", fmt.Errorf("invalid ghcr token")
	}

	headDigest := func(tag string) (string, error) {
		u := fmt.Sprintf("%s/v2/%s/manifests/%s", s.ghcrBase(), imageRepo, tag)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, u, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+tokBody.Token)
		req.Header.Set("User-Agent", "cdt-ecs-release-check")
		req.Header.Set("Accept", "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json")
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("manifest %s status %d", tag, resp.StatusCode)
		}
		return strings.TrimSpace(resp.Header.Get("Docker-Content-Digest")), nil
	}

	latestDigest, err = headDigest(targetTag)
	if err != nil || latestDigest == "" {
		if err == nil {
			err = fmt.Errorf("empty latest digest")
		}
		return "", "", err
	}
	if currentTag != "" && safeShellString(currentTag) == currentTag && !strings.ContainsAny(currentTag, "/?#") {
		if d, dErr := headDigest(currentTag); dErr == nil && d != "" {
			currentDigest = d
		}
	}
	return latestDigest, currentDigest, nil
}

func (s *Server) queryLatestContainerCIRun(ctx context.Context, client *http.Client) (headSHA, publishedAt, summary string, err error) {
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	u := fmt.Sprintf("%s/repos/%s/actions/workflows/ci-docker.yml/runs?branch=main&status=success&per_page=1", s.githubAPIBase(), defaultGitHubRepo)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u, nil)
	if err != nil {
		return "", "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "cdt-ecs-release-check")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", "", fmt.Errorf("github api status %d", resp.StatusCode)
	}
	var body struct {
		WorkflowRuns []struct {
			HeadSHA    string `json:"head_sha"`
			UpdatedAt  string `json:"updated_at"`
			HeadCommit struct {
				Message   string `json:"message"`
				Timestamp string `json:"timestamp"`
			} `json:"head_commit"`
		} `json:"workflow_runs"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", "", "", err
	}
	if len(body.WorkflowRuns) == 0 {
		return "", "", "", fmt.Errorf("no successful container build")
	}
	run := body.WorkflowRuns[0]
	firstLine := strings.TrimSpace(strings.Split(run.HeadCommit.Message, "\n")[0])
	runes := []rune(firstLine)
	if len(runes) > 120 {
		firstLine = string(runes[:120]) + "…"
	}
	pub := strings.TrimSpace(run.UpdatedAt)
	if pub == "" {
		pub = strings.TrimSpace(run.HeadCommit.Timestamp)
	}
	return strings.TrimSpace(run.HeadSHA), pub, firstLine, nil
}
