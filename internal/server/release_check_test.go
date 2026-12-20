package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestDetectDeploymentModesAndMountSafety(t *testing.T) {
	mkProbe := func(env map[string]string, files map[string]string) deployEnvProbe {
		return deployEnvProbe{
			getenv: func(k string) string { return env[k] },
			fileExists: func(p string) bool {
				_, ok := files[p]
				return ok
			},
			readFile: func(p string) ([]byte, error) {
				v, ok := files[p]
				if !ok {
					return nil, os.ErrNotExist
				}
				return []byte(v), nil
			},
			getwd: func() (string, error) { return "/srv/app", nil },
		}
	}

	// 1. Docker Compose with /migration-data + named Compose volume.
	dep := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(map[string]string{}, map[string]string{
		"/.dockerenv": "",
		"/proc/self/mountinfo": strings.Join([]string{
			"872 863 254:3 /root/ecs-controller/data /migration-data ro,relatime - ext4 /dev/vda3 rw",
			"902 863 254:3 /var/lib/docker/volumes/ecs-controller_controller_data/_data /var/lib/ecs-controller rw,relatime - ext4 /dev/vda3 rw",
		}, "\n"),
		"/etc/resolv.conf": "nameserver 127.0.0.11\n",
	}))
	if dep.Mode != "docker_compose" || !dep.InContainer || !dep.DataMounted || dep.DataMountType != "named_volume" || dep.VolumeName != "ecs-controller_controller_data" {
		t.Fatalf("unexpected docker_compose detection: %+v", dep)
	}
	if len(dep.Commands) == 0 || dep.Commands[0].Mode != "docker_compose" || !dep.Commands[0].Recommended {
		t.Fatalf("expected docker_compose command first & recommended, got %+v", dep.Commands)
	}

	// 2. Standalone docker run with ephemeral data dir (no mount -> warning!).
	depRun := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(map[string]string{}, map[string]string{
		"/.dockerenv":          "",
		"/proc/self/mountinfo": "10 1 0:1 / / rw - overlay overlay rw\n",
		"/etc/resolv.conf":     "nameserver 8.8.8.8\n",
	}))
	if depRun.Mode != "docker_run" || depRun.DataMounted || depRun.DataMountType != "ephemeral" || !strings.Contains(depRun.Evidence, "警告") {
		t.Fatalf("unexpected ephemeral docker_run detection: %+v", depRun)
	}
	if depRun.Commands[0].Mode != "docker_run" || !depRun.Commands[0].Recommended {
		t.Fatalf("expected docker_run command recommended first, got %+v", depRun.Commands[0])
	}

	// 3. Podman container.
	depPod := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(map[string]string{}, map[string]string{
		"/run/.containerenv": "",
	}))
	if depPod.Mode != "podman" || depPod.Commands[0].Mode != "podman" {
		t.Fatalf("expected podman detection, got %+v", depPod)
	}

	// 4. Kubernetes.
	depK8s := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(map[string]string{
		"KUBERNETES_SERVICE_HOST": "10.96.0.1",
	}, map[string]string{}))
	if depK8s.Mode != "kubernetes" || depK8s.Commands[0].Mode != "kubernetes" {
		t.Fatalf("expected kubernetes detection, got %+v", depK8s)
	}

	// 5. Explicit ECS_DEPLOY_MODE=deploy-script.
	depScript := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(map[string]string{
		"ECS_DEPLOY_MODE": "deploy-script",
	}, map[string]string{"/.dockerenv": ""}))
	if depScript.Mode != "deploy_script" || depScript.Commands[0].Mode != "deploy_script" {
		t.Fatalf("expected deploy_script detection, got %+v", depScript)
	}

	// 6. Native host Systemd.
	depSys := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(map[string]string{
		"INVOCATION_ID": "abc123",
	}, map[string]string{}))
	if depSys.Mode != "systemd" || depSys.InContainer || depSys.Commands[0].Mode != "systemd" {
		t.Fatalf("expected systemd detection, got %+v", depSys)
	}
}

func TestReleaseCheckDualChannelGHCRAndGitHub(t *testing.T) {
	app.SetAllowLoopbackForTest(true)
	t.Cleanup(func() { app.SetAllowLoopbackForTest(false) })

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	origVer, origCommit := app.Version, app.Commit
	defer func() {
		app.Version, app.Commit = origVer, origCommit
	}()

	latestDigest := "sha256:newdigest9999"
	oldDigest := "sha256:olddigest1111"
	ghRateLimited := false
	ghcrHits := 0

	ghcrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			ghcrHits++
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "anon-tok"})
		case r.Method == http.MethodHead && strings.HasSuffix(r.URL.Path, "/manifests/latest"):
			w.Header().Set("Docker-Content-Digest", latestDigest)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodHead && strings.HasSuffix(r.URL.Path, "/manifests/sha-11112222"):
			w.Header().Set("Docker-Content-Digest", oldDigest)
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodHead && strings.HasSuffix(r.URL.Path, "/manifests/sha-99998888"):
			w.Header().Set("Docker-Content-Digest", latestDigest)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghcrSrv.Close()

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ghRateLimited {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"workflow_runs": []map[string]any{
				{
					"head_sha":   "9999888877776666555544443333222211110000",
					"updated_at": "2026-12-20T01:00:00Z",
					"head_commit": map[string]any{
						"message": "feat: 发布最新容器版本\n详细说明",
					},
				},
			},
		})
	}))
	defer ghSrv.Close()

	srv := New(st, t.TempDir(), "", "tok", nil)
	srv.ReleaseGHCRBaseURL = ghcrSrv.URL
	srv.ReleaseGitHubAPIBaseURL = ghSrv.URL

	// Case 1: Outdated running container (sha-11112222) -> UpdateAvailable=true!
	app.Version = "sha-11112222"
	app.Commit = "1111222233334444555566667777888899990000"
	rel := srv.getReleaseStatus(context.Background(), true, false)
	if !rel.Checked || !rel.UpdateAvailable || rel.LocalDev || rel.Source != "ghcr+github" || rel.LatestVersion != "sha-99998888" || rel.Summary != "feat: 发布最新容器版本" {
		t.Fatalf("expected update available via ghcr+github, got %+v", rel)
	}
	if rel.ContainerPageURL != defaultContainerPageURL {
		t.Fatalf("unexpected container URL: %q", rel.ContainerPageURL)
	}

	// Case 2: Subsequent read uses 6h cache (no extra GHCR call).
	hitsBefore := ghcrHits
	relCached := srv.getReleaseStatus(context.Background(), true, false)
	if ghcrHits != hitsBefore || !relCached.UpdateAvailable {
		t.Fatalf("expected cached release status without extra HTTP hit")
	}

	// Case 3: Up-to-date container (sha-99998888) -> UpdateAvailable=false!
	srv.releaseMu.Lock()
	srv.releaseCache = nil
	srv.releaseMu.Unlock()
	app.Version = "sha-99998888"
	app.Commit = "9999888877776666555544443333222211110000"
	relUpToDate := srv.getReleaseStatus(context.Background(), true, false)
	if !relUpToDate.Checked || relUpToDate.UpdateAvailable {
		t.Fatalf("expected up-to-date container UpdateAvailable=false, got %+v", relUpToDate)
	}

	// Case 4: GitHub API 403 rate-limited while GHCR still detects outdated container cleanly!
	ghRateLimited = true
	srv.releaseMu.Lock()
	srv.releaseCache = nil
	srv.releaseMu.Unlock()
	app.Version = "sha-11112222"
	app.Commit = "1111222233334444555566667777888899990000"
	relGHCR := srv.getReleaseStatus(context.Background(), true, false)
	if !relGHCR.UpdateAvailable || relGHCR.Source != "ghcr" || relGHCR.Error != "" {
		t.Fatalf("expected GHCR-only detection to succeed under GitHub API 403, got %+v", relGHCR)
	}

	// Case 5: Local dev build -> LocalDev=true, UpdateAvailable=false.
	ghRateLimited = false
	srv.releaseMu.Lock()
	srv.releaseCache = nil
	srv.releaseMu.Unlock()
	app.Version = "dev"
	app.Commit = "dev"
	relDev := srv.getReleaseStatus(context.Background(), true, false)
	if !relDev.LocalDev || relDev.UpdateAvailable || relDev.LatestVersion != "sha-99998888" {
		t.Fatalf("expected local dev status, got %+v", relDev)
	}
}

func TestDigestPinnedECSImagePreservedAndMaliciousRejected(t *testing.T) {
	mkProbe := func(img string) deployEnvProbe {
		return deployEnvProbe{
			getenv: func(k string) string {
				if k == "ECS_IMAGE" {
					return img
				}
				return ""
			},
			fileExists: func(p string) bool { return p == "/.dockerenv" },
			readFile:   func(p string) ([]byte, error) { return nil, os.ErrNotExist },
			getwd:      func() (string, error) { return "/app", nil },
		}
	}

	pinned := "ghcr.io/clawpai/cdt-ecs@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	dep := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(pinned))
	if dep.Image != pinned {
		t.Fatalf("digest-pinned ECS_IMAGE fell back to %q, want %q", dep.Image, pinned)
	}
	if dep.ContainerPageURL != defaultContainerPageURL {
		t.Fatalf("unexpected container URL for digest-pinned image: %q", dep.ContainerPageURL)
	}
	if len(dep.Commands) == 0 || !strings.Contains(dep.Commands[0].Command, pinned) {
		t.Fatalf("upgrade command did not preserve digest-pinned image: %+v", dep.Commands)
	}

	customPinned := "ghcr.io/myorg/myimg:v2@sha256:abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	depCustom := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(customPinned))
	if depCustom.Image != customPinned {
		t.Fatalf("tagged+digest ECS_IMAGE fell back to %q, want %q", depCustom.Image, customPinned)
	}
	if depCustom.ContainerPageURL != "https://github.com/myorg/pkgs/container/myimg" {
		t.Fatalf("unexpected custom container URL: %q", depCustom.ContainerPageURL)
	}

	// Ensure safeShellString (used for probe script embedding) was NOT loosened to allow '@'.
	if got := safeShellString(pinned); got != "" {
		t.Fatalf("safeShellString must still reject '@', got %q", got)
	}

	// Malicious or malformed image refs must still fall back to defaultImageRef.
	for _, bad := range []string{
		"ghcr.io/clawpai/cdt-ecs;rm -rf /",
		"ghcr.io/clawpai/cdt-ecs$(whoami)",
		"ghcr.io/clawpai/cdt-ecs`id`",
		"-v/:/host",
		"ghcr.io/clawpai/cdt-ecs@bad",
		"ghcr.io/clawpai/cdt-ecs@sha256:short",
		"ghcr.io/clawpai/cdt-ecs@sha256:0123456789abcdef0123456789abcdef@extra",
	} {
		depBad := detectDeploymentWith("/var/lib/ecs-controller", mkProbe(bad))
		if depBad.Image != defaultImageRef {
			t.Fatalf("malicious ECS_IMAGE %q was not rejected: got %q", bad, depBad.Image)
		}
	}
}
