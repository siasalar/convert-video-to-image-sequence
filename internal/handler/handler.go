package handler

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"frameforge/internal/ffmpeg"
	"frameforge/internal/model"
)

var videoExts = map[string]bool{
	".mp4": true, ".avi": true, ".mkv": true, ".mov": true,
	".wmv": true, ".flv": true, ".webm": true, ".m4v": true,
	".mpg": true, ".mpeg": true, ".3gp": true, ".ts": true,
	".mts": true, ".vob": true, ".ogv": true,
}

// Handler holds server state and implements HTTP handlers.
type Handler struct {
	tempDir      string
	mu           sync.Mutex
	video        *model.VideoInfo
	thumbs       []string
	cancelFn     context.CancelFunc
	lastOutputDir string
}

func New(tempDir string) *Handler {
	return &Handler{tempDir: tempDir}
}

// RegisterRoutes attaches all API routes to the given mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/upload", h.handleUpload)
	mux.HandleFunc("POST /api/video/load", h.handleLoadVideo)
	mux.HandleFunc("GET /api/video/info", h.handleVideoInfo)
	mux.HandleFunc("GET /api/video/stream", h.handleVideoStream)
	mux.HandleFunc("POST /api/convert", h.handleConvert)
	mux.HandleFunc("POST /api/convert/cancel", h.handleCancelConvert)
	mux.HandleFunc("GET /api/browse", h.handleBrowse)
	mux.HandleFunc("GET /api/browse/roots", h.handleBrowseRoots)
	mux.HandleFunc("POST /api/open-dir", h.handleOpenDir)
	mux.HandleFunc("POST /api/pick-folder", h.handlePickFolder)
	mux.HandleFunc("GET /api/output/file", h.handleOutputFile)
	mux.HandleFunc("GET /api/output/zip", h.handleOutputZip)
}

// handleUpload receives a multipart video file and stores it in tempDir.
func (h *Handler) handleUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<30) // 10 GB limit

	if err := r.ParseMultipartForm(512 << 20); err != nil {
		jsonError(w, "File too large or invalid upload", http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("video")
	if err != nil {
		jsonError(w, "No video file in request", http.StatusBadRequest)
		return
	}
	defer file.Close()

	destPath := filepath.Join(h.tempDir, header.Filename)
	dest, err := os.Create(destPath)
	if err != nil {
		jsonError(w, "Failed to save file", http.StatusInternalServerError)
		return
	}
	defer dest.Close()

	if _, err := io.Copy(dest, file); err != nil {
		jsonError(w, "Failed to write file", http.StatusInternalServerError)
		return
	}

	h.loadVideoFile(w, destPath)
}

// handleLoadVideo loads a video from a local path (no upload).
func (h *Handler) handleLoadVideo(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
		jsonError(w, "Missing path", http.StatusBadRequest)
		return
	}
	if _, err := os.Stat(body.Path); err != nil {
		jsonError(w, "File not found", http.StatusNotFound)
		return
	}
	h.loadVideoFile(w, body.Path)
}

func (h *Handler) loadVideoFile(w http.ResponseWriter, path string) {
	info, err := ffmpeg.Probe(path)
	if err != nil {
		jsonError(w, "Cannot read video: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}

	thumbs, err := ffmpeg.GenerateThumbnails(path, h.tempDir, 10, info.Duration)
	if err != nil {
		thumbs = []string{} // non-fatal
	}

	h.mu.Lock()
	h.video = info
	h.thumbs = thumbs
	h.mu.Unlock()

	jsonOK(w, map[string]any{
		"info":       info,
		"thumbnails": thumbs,
	})
}

func (h *Handler) handleVideoInfo(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	info := h.video
	thumbs := h.thumbs
	h.mu.Unlock()

	if info == nil {
		jsonError(w, "No video loaded", http.StatusNotFound)
		return
	}
	jsonOK(w, map[string]any{"info": info, "thumbnails": thumbs})
}

// handleVideoStream serves the raw video file for HTML5 <video> playback.
func (h *Handler) handleVideoStream(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	info := h.video
	h.mu.Unlock()

	if info == nil {
		http.Error(w, "No video loaded", http.StatusNotFound)
		return
	}
	http.ServeFile(w, r, info.Path)
}

// handleConvert starts conversion and streams SSE progress events.
func (h *Handler) handleConvert(w http.ResponseWriter, r *http.Request) {
	var req model.ConvertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	h.mu.Lock()
	info := h.video
	h.mu.Unlock()

	if info == nil {
		jsonError(w, "No video loaded", http.StatusNotFound)
		return
	}

	req.VideoPath = info.Path

	// Always convert to a staging directory first (for ZIP support).
	// In browser mode, JS downloads from here. In server mode, we copy to the user's dir after.
	browserMode := req.OutputDir == "__browser__"
	userOutputDir := req.OutputDir
	stagingDir := filepath.Join(h.tempDir, "browser_output")
	os.RemoveAll(stagingDir)
	os.MkdirAll(stagingDir, 0o755)
	req.OutputDir = stagingDir

	// SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	flusher, ok := w.(http.Flusher)
	if !ok {
		jsonError(w, "Streaming not supported", http.StatusInternalServerError)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	h.mu.Lock()
	h.cancelFn = cancel
	h.mu.Unlock()
	defer cancel()

	sendEvent := func(evt model.ProgressEvent) {
		data, _ := json.Marshal(evt)
		fmt.Fprintf(w, "data: %s\n\n", data)
		flusher.Flush()
	}

	sendEvent(model.ProgressEvent{
		Type:    "progress",
		Percent: 0,
		Message: "Starting conversion...",
	})

	err := ffmpeg.ExtractFrames(ctx, &req, info, sendEvent)
	if err != nil {
		sendEvent(model.ProgressEvent{
			Type:    "error",
			Message: err.Error(),
		})
		return
	}

	// Store staging dir for the ZIP endpoint
	h.mu.Lock()
	h.lastOutputDir = stagingDir
	h.mu.Unlock()

	completeEvt := model.ProgressEvent{
		Type:    "complete",
		Percent: 100,
		Message: "Conversion complete!",
	}

	if browserMode {
		completeEvt.OutputPath = stagingDir
		// Include list of generated files so JS can download them
		entries, _ := os.ReadDir(stagingDir)
		for _, e := range entries {
			if !e.IsDir() {
				completeEvt.Files = append(completeEvt.Files, e.Name())
			}
		}
	} else {
		// Copy converted files from staging to user's chosen directory
		os.MkdirAll(userOutputDir, 0o755)
		entries, _ := os.ReadDir(stagingDir)
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			src := filepath.Join(stagingDir, e.Name())
			dst := filepath.Join(userOutputDir, e.Name())
			if data, err := os.ReadFile(src); err == nil {
				os.WriteFile(dst, data, 0o644)
			}
		}
		completeEvt.OutputPath = userOutputDir
	}

	sendEvent(completeEvt)
}

func (h *Handler) handleCancelConvert(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	cancel := h.cancelFn
	h.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	jsonOK(w, map[string]string{"status": "cancelled"})
}

// handleBrowse lists the contents of a directory.
func (h *Handler) handleBrowse(w http.ResponseWriter, r *http.Request) {
	dirPath := r.URL.Query().Get("path")
	mode := r.URL.Query().Get("mode") // "video" or "dir"

	if dirPath == "" {
		home, _ := os.UserHomeDir()
		dirPath = home
	}

	dirPath = filepath.Clean(dirPath)
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		jsonError(w, "Cannot read directory: "+err.Error(), http.StatusBadRequest)
		return
	}

	var items []model.DirEntry
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue // hide hidden files
		}

		info, err := e.Info()
		if err != nil {
			continue
		}

		entry := model.DirEntry{
			Name:  name,
			Path:  filepath.Join(dirPath, name),
			IsDir: e.IsDir(),
			Size:  info.Size(),
		}

		if mode == "video" && !e.IsDir() {
			ext := strings.ToLower(filepath.Ext(name))
			if !videoExts[ext] {
				continue
			}
		}

		if mode == "dir" && !e.IsDir() {
			continue
		}

		items = append(items, entry)
	}

	// Sort: directories first, then alphabetical
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})

	parent := filepath.Dir(dirPath)
	if parent == dirPath {
		parent = ""
	}

	jsonOK(w, model.BrowseResponse{
		Current: dirPath,
		Parent:  parent,
		Entries: items,
	})
}

// handleBrowseRoots returns filesystem roots (drive letters on Windows, / on Unix).
func (h *Handler) handleBrowseRoots(w http.ResponseWriter, r *http.Request) {
	var roots []model.DirEntry

	if runtime.GOOS == "windows" {
		for c := 'A'; c <= 'Z'; c++ {
			drive := string(c) + ":\\"
			if _, err := os.Stat(drive); err == nil {
				roots = append(roots, model.DirEntry{
					Name:  string(c) + ":",
					Path:  drive,
					IsDir: true,
				})
			}
		}
	} else {
		roots = append(roots, model.DirEntry{
			Name:  "/",
			Path:  "/",
			IsDir: true,
		})
	}

	home, _ := os.UserHomeDir()
	jsonOK(w, map[string]any{
		"roots": roots,
		"home":  home,
	})
}

// handleOpenDir opens a directory in the native file manager.
func (h *Handler) handleOpenDir(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
		jsonError(w, "Missing path", http.StatusBadRequest)
		return
	}

	dirPath := filepath.Clean(body.Path)

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", dirPath)
	case "darwin":
		cmd = exec.Command("open", body.Path)
	default:
		cmd = exec.Command("xdg-open", body.Path)
	}
	cmd.Start() // fire-and-forget

	jsonOK(w, map[string]string{"status": "ok"})
}

// handlePickFolder opens the native OS folder picker dialog and returns the selected path.
func (h *Handler) handlePickFolder(w http.ResponseWriter, r *http.Request) {
	selected, err := nativePickFolder()
	if err != nil {
		// Picker not available — tell JS to fall back to in-app browser
		jsonError(w, err.Error(), http.StatusNotImplemented)
		return
	}
	// Empty string means user cancelled — not an error
	jsonOK(w, map[string]string{"path": selected})
}

// handleOutputFile serves a single file from the browser_output temp directory.
// Used by the browser to download converted frames and write them via File System Access API.
func (h *Handler) handleOutputFile(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, "/\\") {
		http.Error(w, "Invalid file name", http.StatusBadRequest)
		return
	}
	filePath := filepath.Join(h.tempDir, "browser_output", name)
	http.ServeFile(w, r, filePath)
}

// handleOutputZip streams all converted files as a ZIP archive.
func (h *Handler) handleOutputZip(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	outDir := h.lastOutputDir
	h.mu.Unlock()

	if outDir == "" {
		http.Error(w, "No conversion output available", http.StatusNotFound)
		return
	}

	entries, err := os.ReadDir(outDir)
	if err != nil {
		http.Error(w, "No output files found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="frames.zip"`)

	zw := zip.NewWriter(w)
	defer zw.Close()

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		f, err := os.Open(filepath.Join(outDir, e.Name()))
		if err != nil {
			continue
		}
		fw, err := zw.Create(e.Name())
		if err != nil {
			f.Close()
			continue
		}
		io.Copy(fw, f)
		f.Close()
	}
}

func jsonOK(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
