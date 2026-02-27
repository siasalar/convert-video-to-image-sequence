package ffmpeg

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"frameforge/internal/model"
)

type probeResult struct {
	Streams []probeStream `json:"streams"`
	Format  probeFormat   `json:"format"`
}

type probeStream struct {
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	RFrameRate   string `json:"r_frame_rate"`
	AvgFrameRate string `json:"avg_frame_rate"`
	NbFrames     string `json:"nb_frames"`
	Duration     string `json:"duration"`
	CodecName    string `json:"codec_name"`
}

type probeFormat struct {
	Duration   string `json:"duration"`
	Size       string `json:"size"`
	FormatName string `json:"format_name"`
}

// CheckInstalled verifies that ffmpeg and ffprobe are in PATH.
func CheckInstalled() error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("ffmpeg not found in PATH – install from https://ffmpeg.org/download.html")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return fmt.Errorf("ffprobe not found in PATH – install from https://ffmpeg.org/download.html")
	}
	return nil
}

// baseArgs returns flags shared by every ffmpeg invocation:
// disable stdin, auto hardware-accel, use all CPU threads.
func baseArgs() []string {
	return []string{
		"-nostdin",
		"-hwaccel", "auto",
		"-threads", strconv.Itoa(runtime.NumCPU()),
		"-y",
	}
}

// Probe extracts video metadata using ffprobe.
func Probe(path string) (*model.VideoInfo, error) {
	cmd := exec.Command("ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		"-select_streams", "v:0",
		path,
	)
	cmd.Stdin = nil
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe failed: %w", err)
	}

	var result probeResult
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, fmt.Errorf("failed to parse ffprobe output: %w", err)
	}
	if len(result.Streams) == 0 {
		return nil, fmt.Errorf("no video stream found in file")
	}

	s := result.Streams[0]

	fps := parseFraction(s.RFrameRate)
	if fps <= 0 {
		fps = parseFraction(s.AvgFrameRate)
	}

	duration := parseFloat(s.Duration)
	if duration <= 0 {
		duration = parseFloat(result.Format.Duration)
	}

	frameCount := parseInt(s.NbFrames)
	if frameCount <= 0 && fps > 0 && duration > 0 {
		frameCount = int(math.Round(fps * duration))
	}

	return &model.VideoInfo{
		Path:       path,
		FileName:   filepath.Base(path),
		Duration:   duration,
		Width:      s.Width,
		Height:     s.Height,
		FPS:        math.Round(fps*100) / 100,
		FrameCount: frameCount,
		Codec:      s.CodecName,
		Size:       parseInt64(result.Format.Size),
		Format:     result.Format.FormatName,
	}, nil
}

// GenerateThumbnails extracts evenly-spaced thumbnails using fast keyframe seeking.
// Each thumbnail uses -ss before -i for near-instant seeking, producing results
// much faster than decoding the entire video with a fps filter.
func GenerateThumbnails(videoPath, tmpDir string, count int, duration float64) ([]string, error) {
	if duration <= 0 {
		return nil, fmt.Errorf("cannot determine video duration")
	}

	thumbDir := filepath.Join(tmpDir, "thumbs")
	os.MkdirAll(thumbDir, 0o755)

	// Clean previous thumbnails
	entries, _ := os.ReadDir(thumbDir)
	for _, e := range entries {
		os.Remove(filepath.Join(thumbDir, e.Name()))
	}

	// Generate each thumbnail with fast keyframe seeking (-ss before -i).
	// This seeks to the nearest keyframe first, then decodes only 1 frame.
	thumbnails := make([]string, 0, count)
	interval := duration / float64(count)

	for i := 0; i < count; i++ {
		seekTime := interval*float64(i) + interval/2
		if seekTime >= duration {
			seekTime = duration - 0.1
		}
		outPath := filepath.Join(thumbDir, fmt.Sprintf("thumb_%03d.jpg", i))

		args := []string{
			"-nostdin", "-y",
			"-ss", fmt.Sprintf("%.3f", seekTime),
			"-i", videoPath,
			"-frames:v", "1",
			"-vf", "scale=200:-1:flags=fast_bilinear",
			"-q:v", "8",
			outPath,
		}

		cmd := exec.Command("ffmpeg", args...)
		cmd.Stdout = nil
		cmd.Stderr = nil
		if err := cmd.Run(); err != nil {
			continue // skip failed thumbnails
		}

		data, err := os.ReadFile(outPath)
		if err != nil {
			continue
		}
		thumbnails = append(thumbnails, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(data))
	}

	return thumbnails, nil
}

// ExtractFrames runs the conversion using FFmpeg.
func ExtractFrames(ctx context.Context, req *model.ConvertRequest, info *model.VideoInfo, progressFn func(model.ProgressEvent)) error {
	if err := os.MkdirAll(req.OutputDir, 0o755); err != nil {
		return fmt.Errorf("cannot create output directory: %w", err)
	}

	startTime := 0.0
	endTime := info.Duration
	if info.FPS > 0 {
		if req.StartFrame > 0 {
			startTime = float64(req.StartFrame) / info.FPS
		}
		if req.EndFrame > 0 && req.EndFrame < info.FrameCount {
			endTime = float64(req.EndFrame) / info.FPS
		}
	}

	fps := req.FPS
	if fps <= 0 {
		fps = info.FPS
	}

	totalFrames := int(math.Ceil((endTime - startTime) * fps))
	if totalFrames <= 0 {
		totalFrames = 1
	}

	switch req.Format {
	case "gif":
		return extractGIF(ctx, req, startTime, endTime, fps, totalFrames, progressFn)
	default:
		return extractImages(ctx, req, startTime, endTime, fps, totalFrames, progressFn)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// uniquePrefix returns a prefix that won't collide with existing files in dir.
// If dir already contains files starting with "frame_", it tries "frame (1)_", "frame (2)_", etc.
func uniquePrefix(dir, prefix, ext string) string {
	// Check if any file matching this prefix exists
	pattern := filepath.Join(dir, prefix+"_*")
	if matches, _ := filepath.Glob(pattern); len(matches) == 0 {
		return prefix
	}
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s (%d)", prefix, i)
		pattern = filepath.Join(dir, candidate+"_*")
		if matches, _ := filepath.Glob(pattern); len(matches) == 0 {
			return candidate
		}
	}
}

func extractImages(ctx context.Context, req *model.ConvertRequest, startTime, endTime, fps float64, totalFrames int, progressFn func(model.ProgressEvent)) error {
	prefix := req.Prefix
	if prefix == "" {
		prefix = "frame"
	}

	ext := req.Format
	if ext == "" {
		ext = "jpg"
	}

	prefix = uniquePrefix(req.OutputDir, prefix, ext)
	outputPattern := filepath.Join(req.OutputDir, fmt.Sprintf("%s_%%06d.%s", prefix, ext))

	// Build video filter chain
	vf := fmt.Sprintf("fps=%g", fps)
	if req.Width > 0 || req.Height > 0 {
		w, h := req.Width, req.Height
		if w <= 0 {
			w = -1
		}
		if h <= 0 {
			h = -1
		}
		vf += fmt.Sprintf(",scale=%d:%d:flags=lanczos", w, h)
	}

	duration := endTime - startTime
	args := baseArgs()
	args = append(args,
		"-ss", fmt.Sprintf("%.3f", startTime),
		"-i", req.VideoPath,
		"-t", fmt.Sprintf("%.3f", duration),
		"-vf", vf,
		"-fps_mode", "passthrough",
		"-progress", "pipe:1",
	)

	// Force image2 muxer so each frame is a separate file (without this,
	// FFmpeg's webp muxer creates a single animated WebP instead of a sequence).
	args = append(args, "-f", "image2")

	// Format-specific quality & encoding flags
	switch ext {
	case "jpg":
		q := mapQuality(req.Quality, 1, 31, true) // 1=best, 31=worst
		args = append(args, "-q:v", strconv.Itoa(q))
	case "webp":
		args = append(args,
			"-c:v", "libwebp",
			"-quality", strconv.Itoa(clamp(req.Quality, 1, 100)),
			"-preset", "photo",
			"-compression_level", "4",
		)
	}

	args = append(args, outputPattern)

	return runWithProgress(ctx, args, totalFrames, progressFn)
}

func extractGIF(ctx context.Context, req *model.ConvertRequest, startTime, endTime, fps float64, totalFrames int, progressFn func(model.ProgressEvent)) error {
	prefix := req.Prefix
	if prefix == "" {
		prefix = "output"
	}
	// Find a unique name if the file already exists
	outputPath := filepath.Join(req.OutputDir, prefix+".gif")
	for i := 1; fileExists(outputPath); i++ {
		outputPath = filepath.Join(req.OutputDir, fmt.Sprintf("%s (%d).gif", prefix, i))
	}

	scaleW := -1
	if req.Width > 0 {
		scaleW = req.Width
	}

	// High-quality GIF: per-frame palette with Lanczos scaling and Floyd-Steinberg dithering
	vf := fmt.Sprintf(
		"fps=%g,scale=%d:-1:flags=lanczos,split[s0][s1];[s0]palettegen=max_colors=256:stats_mode=diff[p];[s1][p]paletteuse=dither=floyd_steinberg",
		fps, scaleW,
	)

	duration := endTime - startTime
	args := baseArgs()
	args = append(args,
		"-ss", fmt.Sprintf("%.3f", startTime),
		"-i", req.VideoPath,
		"-t", fmt.Sprintf("%.3f", duration),
		"-vf", vf,
		"-loop", "0",
		"-progress", "pipe:1",
		outputPath,
	)

	return runWithProgress(ctx, args, totalFrames, progressFn)
}

func runWithProgress(ctx context.Context, args []string, totalFrames int, progressFn func(model.ProgressEvent)) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = nil

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffmpeg failed to start: %w", err)
	}

	scanner := bufio.NewScanner(stdout)
	currentFrame := 0

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "frame=") {
			val := strings.TrimSpace(strings.TrimPrefix(line, "frame="))
			if n, err := strconv.Atoi(val); err == nil {
				currentFrame = n
				pct := float64(currentFrame) / float64(totalFrames) * 100
				if pct > 100 {
					pct = 100
				}
				progressFn(model.ProgressEvent{
					Type:    "progress",
					Current: currentFrame,
					Total:   totalFrames,
					Percent: math.Round(pct*10) / 10,
					Message: fmt.Sprintf("Processing frame %d / %d", currentFrame, totalFrames),
				})
			}
		}
	}

	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("conversion cancelled")
		}
		return fmt.Errorf("ffmpeg error: %w", err)
	}

	return nil
}

// mapQuality maps a 1-100 user quality value to a codec-specific range.
func mapQuality(userQ, low, high int, invert bool) int {
	q := clamp(userQ, 1, 100)
	ratio := float64(q-1) / 99.0
	if invert {
		ratio = 1 - ratio
	}
	return low + int(math.Round(ratio*float64(high-low)))
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func parseFraction(s string) float64 {
	parts := strings.Split(s, "/")
	if len(parts) == 2 {
		num := parseFloat(parts[0])
		den := parseFloat(parts[1])
		if den != 0 {
			return num / den
		}
	}
	return parseFloat(s)
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

func parseInt(s string) int {
	i, _ := strconv.Atoi(strings.TrimSpace(s))
	return i
}

func parseInt64(s string) int64 {
	i, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return i
}
