package apiserver

import (
	"agent-orchestrator/internal/service"
	"agent-orchestrator/internal/tmuxops"
	"bufio"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"go.uber.org/zap"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Handler struct {
	manager *service.Manager
	logger  *zap.Logger
}

type wsMessage struct {
	Type    string `json:"type"`
	Content string `json:"content"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type pasteImageRequest struct {
	FeatureName string `json:"feature_name"`
	FileName    string `json:"file_name,omitempty"`
	MimeType    string `json:"mime_type,omitempty"`
	DataBase64  string `json:"data_base64"`
}

var (
	ansiCSIPattern    = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
	ansiOSCPattern    = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	ansiDCSPattern    = regexp.MustCompile(`\x1bP[^\x1b]*(?:\x1b\\)`)
	ansiSinglePattern = regexp.MustCompile(`\x1b[@-_]`)
)

func NewHandler(manager *service.Manager, logger *zap.Logger) http.Handler {
	if logger == nil {
		logger = zap.NewNop()
	}
	h := &Handler{
		manager: manager,
		logger:  logger.Named("api"),
	}
	mux := http.NewServeMux()

	mux.HandleFunc("/api/health", h.handleHealth)
	mux.HandleFunc("/api/repos", h.handleRepos)
	mux.HandleFunc("/api/github/status", h.handleGitHubStatus)
	mux.HandleFunc("/api/github/repos", h.handleGitHubRepos)
	mux.HandleFunc("/api/github/import", h.handleGitHubImport)
	mux.HandleFunc("/api/features", h.handleFeatures)
	mux.HandleFunc("/api/feature", h.handleFeature)
	mux.HandleFunc("/api/feature/repo", h.handleFeatureRepo)
	mux.HandleFunc("/api/feature/repo/start", h.handleStartFeatureRepo)
	mux.HandleFunc("/api/feature/repo/stop", h.handleStopFeatureRepo)
	mux.HandleFunc("/api/feature/repo/logs", h.handleFeatureRepoLogs)
	mux.HandleFunc("/api/feature/paste-image", h.handleFeaturePasteImage)
	mux.HandleFunc("/api/ws/feature/repo/logs", h.handleFeatureRepoLogsWS)
	mux.HandleFunc("/api/feature/inspect", h.handleInspect)
	mux.HandleFunc("/api/ws/feature", h.handleFeatureWS)

	return withRequestLogging(h.logger, withCORS(mux))
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) handleRepos(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		repos, err := h.manager.AvailableRepoConfigs()
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"registry_path": h.manager.RegistryPath(),
			"repos":         repos,
		})
	case http.MethodPost:
		var req service.CreateRepoInput
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		repo, err := h.manager.CreateRepo(req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]interface{}{
			"repo":          repo,
			"registry_path": h.manager.RegistryPath(),
		})
	case http.MethodDelete:
		repoKey := strings.TrimSpace(r.URL.Query().Get("key"))
		if repoKey == "" {
			writeError(w, http.StatusBadRequest, "missing query param: key")
			return
		}
		if err := h.manager.DeleteRepo(repoKey); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) handleGitHubStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	status, err := h.manager.GitHubStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"status": status})
}

func (h *Handler) handleGitHubRepos(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	input := service.ListGitHubReposInput{
		Scope: strings.TrimSpace(r.URL.Query().Get("scope")),
		Org:   strings.TrimSpace(r.URL.Query().Get("org")),
	}
	if limitRaw := strings.TrimSpace(r.URL.Query().Get("limit")); limitRaw != "" {
		if n, err := strconv.Atoi(limitRaw); err == nil && n > 0 {
			input.Limit = n
		}
	}

	repos, err := h.manager.ListGitHubRepos(r.Context(), input)
	if err != nil {
		writeError(w, githubErrorStatus(err), err.Error())
		return
	}

	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	if search != "" {
		filtered := repos[:0]
		for _, v := range repos {
			hay := strings.ToLower(v.NameWithOwner + " " + v.Description + " " + v.Language)
			if strings.Contains(hay, search) {
				filtered = append(filtered, v)
			}
		}
		repos = filtered
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"repos": repos})
}

func (h *Handler) handleGitHubImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req service.ImportGitHubRepoInput
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	repo, err := h.manager.ImportGitHubRepo(r.Context(), req)
	if err != nil {
		writeError(w, githubErrorStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"repo":          repo,
		"registry_path": h.manager.RegistryPath(),
	})
}

// githubErrorStatus translates a service-layer error into an HTTP status.
// Authentication-shaped failures become 401; everything else is 400.
func githubErrorStatus(err error) int {
	if err == nil {
		return http.StatusInternalServerError
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "gh auth login") ||
		strings.Contains(msg, "not authenticated") ||
		strings.Contains(msg, "bad credentials") ||
		strings.Contains(msg, "github api error 401") {
		return http.StatusUnauthorized
	}
	if strings.Contains(msg, "github api error 403") {
		return http.StatusForbidden
	}
	if strings.Contains(msg, "already exists") || strings.Contains(msg, "already imported") {
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

func (h *Handler) handleFeatures(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		features, err := h.manager.ListFeatures()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"registry_path": h.manager.RegistryPath(),
			"features":      features,
		})
	case http.MethodPost:
		var req service.CreateFeatureInput
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		record, err := h.manager.CreateFeature(req)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]interface{}{
			"feature":       record,
			"registry_path": h.manager.RegistryPath(),
		})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) handleFeature(w http.ResponseWriter, r *http.Request) {
	featureName := strings.TrimSpace(r.URL.Query().Get("name"))
	if featureName == "" {
		writeError(w, http.StatusBadRequest, "missing query param: name")
		return
	}

	switch r.Method {
	case http.MethodGet:
		feature, err := h.manager.GetFeature(featureName)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"feature": feature})
	case http.MethodDelete:
		force := false
		forceRaw := strings.TrimSpace(r.URL.Query().Get("force"))
		if forceRaw != "" {
			parsed, err := strconv.ParseBool(forceRaw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid force query param")
				return
			}
			force = parsed
		}
		if err := h.manager.DeleteFeature(featureName, force); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) handleFeatureRepo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req service.AddRepoToFeatureInput
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	record, err := h.manager.AddRepoToFeature(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"feature":       record,
		"registry_path": h.manager.RegistryPath(),
	})
}

func (h *Handler) handleStartFeatureRepo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req service.StartRepoForFeatureInput
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	result, err := h.manager.StartRepoForFeature(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"result":        result,
		"registry_path": h.manager.RegistryPath(),
	})
}

func (h *Handler) handleStopFeatureRepo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req service.StopRepoForFeatureInput
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	result, err := h.manager.StopRepoForFeature(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"result":        result,
		"registry_path": h.manager.RegistryPath(),
	})
}

func (h *Handler) handleFeatureRepoLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	featureName := strings.TrimSpace(r.URL.Query().Get("name"))
	repoKey := strings.TrimSpace(r.URL.Query().Get("key"))
	if featureName == "" {
		writeError(w, http.StatusBadRequest, "missing query param: name")
		return
	}
	if repoKey == "" {
		writeError(w, http.StatusBadRequest, "missing query param: key")
		return
	}

	lines := 0
	linesRaw := strings.TrimSpace(r.URL.Query().Get("lines"))
	if linesRaw != "" {
		value, err := strconv.Atoi(linesRaw)
		if err != nil || value <= 0 {
			writeError(w, http.StatusBadRequest, "invalid query param: lines")
			return
		}
		lines = value
	}

	result, err := h.manager.RepoRunLogs(service.RepoRunLogsInput{
		FeatureName: featureName,
		RepoKey:     repoKey,
		Lines:       lines,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"result":        result,
		"registry_path": h.manager.RegistryPath(),
	})
}

func (h *Handler) handleFeatureRepoLogsWS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	featureName := strings.TrimSpace(r.URL.Query().Get("name"))
	repoKey := strings.TrimSpace(r.URL.Query().Get("key"))
	if featureName == "" {
		writeError(w, http.StatusBadRequest, "missing query param: name")
		return
	}
	if repoKey == "" {
		writeError(w, http.StatusBadRequest, "missing query param: key")
		return
	}

	lines := 300
	linesRaw := strings.TrimSpace(r.URL.Query().Get("lines"))
	if linesRaw != "" {
		value, err := strconv.Atoi(linesRaw)
		if err != nil || value <= 0 {
			writeError(w, http.StatusBadRequest, "invalid query param: lines")
			return
		}
		lines = value
	}

	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() {
		_ = conn.Close()
	}()

	_ = conn.WriteJSON(map[string]string{
		"type":    "status",
		"content": fmt.Sprintf("streaming logs for %s/%s", featureName, repoKey),
	})

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	lastSignature := ""
	lastError := ""

	for {
		result, logErr := h.manager.RepoRunLogs(service.RepoRunLogsInput{
			FeatureName: featureName,
			RepoKey:     repoKey,
			Lines:       lines,
		})
		if logErr != nil {
			msg := logErr.Error()
			if msg != lastError {
				if err := conn.WriteJSON(map[string]string{
					"type":    "error",
					"content": msg,
				}); err != nil {
					return
				}
				lastError = msg
			}
		} else {
			lastError = ""
			signature := repoLogSnapshotSignature(result)
			if signature != lastSignature {
				if err := conn.WriteJSON(map[string]interface{}{
					"type":   "logs",
					"result": result,
				}); err != nil {
					return
				}
				lastSignature = signature
			}
		}

		if err := conn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(2*time.Second)); err != nil {
			return
		}
		<-ticker.C
	}
}

func repoLogSnapshotSignature(result service.RepoRunLogsResult) string {
	sum := sha1.Sum([]byte(result.Content))
	return fmt.Sprintf(
		"%s|%s|%d|%t|%x",
		result.LogPath,
		result.UpdatedAt.Format(time.RFC3339Nano),
		result.Lines,
		result.Truncated,
		sum[:],
	)
}

func (h *Handler) handleFeaturePasteImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req pasteImageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	imagePath, err := h.manager.SavePastedImage(req.FeatureName, req.FileName, req.MimeType, req.DataBase64)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	addCmd := fmt.Sprintf("/add %s", imagePath)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"image_path":    imagePath,
		"add_command":   addCmd,
		"registry_path": h.manager.RegistryPath(),
		"feature_name":  strings.TrimSpace(req.FeatureName),
	})
}

func (h *Handler) handleInspect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	featureName := strings.TrimSpace(r.URL.Query().Get("name"))
	if featureName == "" {
		writeError(w, http.StatusBadRequest, "missing query param: name")
		return
	}

	info, err := h.manager.InspectInfo(featureName)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"inspect": info})
}

func (h *Handler) handleFeatureWS(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	if r.Method != http.MethodGet {
		h.logger.Warn("ws request rejected: invalid method",
			zap.String("method", r.Method),
			zap.String("remote_addr", r.RemoteAddr),
		)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	featureName := strings.TrimSpace(r.URL.Query().Get("name"))
	if featureName == "" {
		h.logger.Warn("ws request rejected: missing feature name",
			zap.String("remote_addr", r.RemoteAddr),
		)
		writeError(w, http.StatusBadRequest, "missing query param: name")
		return
	}
	h.logger.Info("ws connect requested",
		zap.String("feature", featureName),
		zap.String("remote_addr", r.RemoteAddr),
	)

	info, err := h.manager.InspectInfo(featureName)
	if err != nil {
		h.logger.Warn("ws inspect failed",
			zap.String("feature", featureName),
			zap.Error(err),
		)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	exists, err := tmuxops.SessionExists(info.TmuxSession)
	if err != nil {
		h.logger.Warn("ws session existence check failed",
			zap.String("feature", featureName),
			zap.String("session", info.TmuxSession),
			zap.Error(err),
		)
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !exists {
		h.logger.Info("ws session missing, attempting recovery",
			zap.String("feature", featureName),
			zap.String("session", info.TmuxSession),
		)

		feature, err := h.manager.GetFeature(featureName)
		if err != nil {
			h.logger.Warn("ws session recovery failed: feature lookup",
				zap.String("feature", featureName),
				zap.Error(err),
			)
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if feature.RootTmpPath == "" {
			h.logger.Warn("ws session recovery failed: empty root tmp path",
				zap.String("feature", featureName),
				zap.String("session", info.TmuxSession),
			)
			writeError(w, http.StatusBadRequest, "tmux session missing and feature root path is empty")
			return
		}
		if _, statErr := os.Stat(feature.RootTmpPath); statErr != nil {
			h.logger.Warn("ws session recovery failed: root path inaccessible",
				zap.String("feature", featureName),
				zap.String("session", info.TmuxSession),
				zap.String("root_tmp_path", feature.RootTmpPath),
				zap.Error(statErr),
			)
			writeError(w, http.StatusBadRequest, fmt.Sprintf("tmux session missing and root path not accessible: %v", statErr))
			return
		}

		launchProviderRaw := strings.TrimSpace(feature.SessionProvider)
		launchProvider, err := service.NormalizeSessionProvider(launchProviderRaw)
		if err != nil {
			h.logger.Warn("ws session recovery failed: invalid session provider",
				zap.String("feature", featureName),
				zap.String("session", info.TmuxSession),
				zap.String("session_provider", launchProviderRaw),
				zap.Error(err),
			)
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		launchCmd, err := h.manager.LaunchCommandForFeature(launchProvider, feature.SessionLaunchCmd, feature.ClaudeLaunchCmd)
		if err != nil {
			h.logger.Warn("ws session recovery failed: provider command resolution",
				zap.String("feature", featureName),
				zap.String("session", info.TmuxSession),
				zap.String("session_provider", launchProvider),
				zap.Error(err),
			)
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := tmuxops.ValidateShellCommand(launchCmd); err != nil {
			h.logger.Warn("ws session recovery failed: invalid launch command",
				zap.String("feature", featureName),
				zap.String("session", info.TmuxSession),
				zap.String("session_provider", launchProvider),
				zap.String("launch_cmd", launchCmd),
				zap.Error(err),
			)
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := tmuxops.CreateSession(info.TmuxSession, feature.RootTmpPath, launchCmd); err != nil {
			h.logger.Warn("ws session recovery failed: tmux create",
				zap.String("feature", featureName),
				zap.String("session", info.TmuxSession),
				zap.String("root_tmp_path", feature.RootTmpPath),
				zap.String("session_provider", launchProvider),
				zap.String("launch_cmd", launchCmd),
				zap.Error(err),
			)
			writeError(w, http.StatusBadRequest, fmt.Sprintf("failed to recreate tmux session: %v", err))
			return
		}
		h.logger.Info("ws session recovery succeeded",
			zap.String("feature", featureName),
			zap.String("session", info.TmuxSession),
			zap.String("root_tmp_path", feature.RootTmpPath),
		)
	}
	if err := tmuxops.SetHistoryLimit(info.TmuxSession, tmuxops.DefaultHistoryLimit); err != nil {
		h.logger.Warn("ws set history-limit failed",
			zap.String("feature", featureName),
			zap.String("session", info.TmuxSession),
			zap.Int("history_limit", tmuxops.DefaultHistoryLimit),
			zap.Error(err),
		)
	}

	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.Warn("ws upgrade failed",
			zap.String("feature", featureName),
			zap.String("session", info.TmuxSession),
			zap.String("remote_addr", r.RemoteAddr),
			zap.Error(err),
		)
		return
	}
	h.logger.Info("ws connected",
		zap.String("feature", featureName),
		zap.String("session", info.TmuxSession),
		zap.String("remote_addr", r.RemoteAddr),
	)
	defer func() {
		_ = conn.Close()
		h.logger.Info("ws disconnected",
			zap.String("feature", featureName),
			zap.String("session", info.TmuxSession),
			zap.Duration("duration", time.Since(start)),
		)
	}()

	_ = conn.WriteJSON(wsMessage{
		Type:    "status",
		Content: fmt.Sprintf("connected to %s", info.TmuxSession),
	})

	readDone := make(chan struct{})
	commandErr := make(chan error, 1)
	historyLinesReq := make(chan int, 2)
	go func() {
		defer close(readDone)
		for {
			var incoming wsMessage
			if err := conn.ReadJSON(&incoming); err != nil {
				return
			}
			switch incoming.Type {
			case "command":
				h.logger.Info("ws command received",
					zap.String("feature", featureName),
					zap.String("session", info.TmuxSession),
					zap.Int("command_len", len(strings.TrimSpace(incoming.Content))),
					zap.String("command_preview", truncateForLog(incoming.Content, 140)),
				)
				if err := tmuxops.SendCommand(info.TmuxSession, incoming.Content); err != nil {
					h.logger.Error("ws command send failed",
						zap.String("feature", featureName),
						zap.String("session", info.TmuxSession),
						zap.Error(err),
					)
					commandErr <- err
					return
				}
			case "key":
				key := strings.TrimSpace(incoming.Content)
				if key == "" {
					continue
				}
				if err := tmuxops.SendKeys(info.TmuxSession, key); err != nil {
					h.logger.Error("ws key send failed",
						zap.String("feature", featureName),
						zap.String("session", info.TmuxSession),
						zap.String("key", truncateForLog(key, 24)),
						zap.Error(err),
					)
					commandErr <- err
					return
				}
			case "paste":
				if incoming.Content == "" {
					continue
				}
				h.logger.Info("ws paste received",
					zap.String("feature", featureName),
					zap.String("session", info.TmuxSession),
					zap.Int("content_len", len(incoming.Content)),
				)
				if err := tmuxops.PasteText(info.TmuxSession, incoming.Content); err != nil {
					h.logger.Error("ws paste send failed",
						zap.String("feature", featureName),
						zap.String("session", info.TmuxSession),
						zap.Error(err),
					)
					commandErr <- err
					return
				}
			case "history":
				requested := strings.TrimSpace(incoming.Content)
				lines, parseErr := strconv.Atoi(requested)
				if parseErr != nil {
					continue
				}
				if lines < 200 {
					lines = 200
				}
				if lines > tmuxops.DefaultHistoryLimit {
					lines = tmuxops.DefaultHistoryLimit
				}
				select {
				case historyLinesReq <- lines:
				default:
				}
				h.logger.Info("ws history window update requested",
					zap.String("feature", featureName),
					zap.String("session", info.TmuxSession),
					zap.Int("lines", lines),
				)
			default:
				continue
			}
		}
	}()

	lastSnapshot := ""
	captureLines := 1000
	ticker := time.NewTicker(450 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case err := <-commandErr:
			h.logger.Warn("ws closing after command error",
				zap.String("feature", featureName),
				zap.String("session", info.TmuxSession),
				zap.Error(err),
			)
			_ = conn.WriteJSON(wsMessage{Type: "error", Content: err.Error()})
			return
		case <-readDone:
			return
		case lines := <-historyLinesReq:
			captureLines = lines
			lastSnapshot = ""
		case <-ticker.C:
			snapshot, err := tmuxops.CapturePane(info.TmuxSession, captureLines)
			if err != nil {
				exists, existsErr := tmuxops.SessionExists(info.TmuxSession)
				if existsErr == nil && !exists {
					h.logger.Info("ws session ended",
						zap.String("feature", featureName),
						zap.String("session", info.TmuxSession),
					)
					_ = conn.WriteJSON(wsMessage{Type: "status", Content: "tmux session ended"})
					return
				}
				h.logger.Error("ws capture pane failed",
					zap.String("feature", featureName),
					zap.String("session", info.TmuxSession),
					zap.Error(err),
				)
				_ = conn.WriteJSON(wsMessage{Type: "error", Content: err.Error()})
				return
			}
			snapshot = sanitizeTerminalSnapshot(snapshot)
			if snapshot == lastSnapshot {
				continue
			}
			lastSnapshot = snapshot
			if err := conn.WriteJSON(wsMessage{
				Type:    "terminal",
				Content: snapshot,
			}); err != nil {
				h.logger.Warn("ws write terminal snapshot failed",
					zap.String("feature", featureName),
					zap.String("session", info.TmuxSession),
					zap.Error(err),
				)
				return
			}
		}
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("response does not implement http.Hijacker")
	}
	return hijacker.Hijack()
}

func (r *statusRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (r *statusRecorder) Push(target string, opts *http.PushOptions) error {
	if pusher, ok := r.ResponseWriter.(http.Pusher); ok {
		return pusher.Push(target, opts)
	}
	return http.ErrNotSupported
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func withRequestLogging(logger *zap.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{
			ResponseWriter: w,
			status:         http.StatusOK,
		}

		next.ServeHTTP(rec, r)
		logger.Info("http request",
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.String("query", r.URL.RawQuery),
			zap.Int("status", rec.status),
			zap.String("remote_addr", r.RemoteAddr),
			zap.Duration("duration", time.Since(start)),
		)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	if strings.TrimSpace(message) == "" {
		message = "unknown error"
	}
	writeJSON(w, status, errorResponse{Error: message})
}

func truncateForLog(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit] + "..."
}

func sanitizeTerminalSnapshot(value string) string {
	if value == "" {
		return ""
	}
	sanitized := ansiOSCPattern.ReplaceAllString(value, "")
	sanitized = ansiDCSPattern.ReplaceAllString(sanitized, "")
	sanitized = ansiCSIPattern.ReplaceAllString(sanitized, "")
	sanitized = ansiSinglePattern.ReplaceAllString(sanitized, "")
	sanitized = strings.ReplaceAll(sanitized, "\r\n", "\n")
	sanitized = strings.ReplaceAll(sanitized, "\r", "\n")
	sanitized = collapseBackspaces(sanitized)
	return stripTerminalControls(sanitized)
}

func collapseBackspaces(value string) string {
	if !strings.ContainsRune(value, '\b') {
		return value
	}
	out := make([]rune, 0, len(value))
	for _, r := range value {
		if r == '\b' {
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

func stripTerminalControls(value string) string {
	out := make([]rune, 0, len(value))
	for _, r := range value {
		if r == '\n' || r == '\t' {
			out = append(out, r)
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}
