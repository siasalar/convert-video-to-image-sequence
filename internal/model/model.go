package model

// VideoInfo holds metadata extracted from a video file via ffprobe.
type VideoInfo struct {
	Path       string  `json:"path"`
	FileName   string  `json:"fileName"`
	Duration   float64 `json:"duration"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	FPS        float64 `json:"fps"`
	FrameCount int     `json:"frameCount"`
	Codec      string  `json:"codec"`
	Size       int64   `json:"size"`
	Format     string  `json:"format"`
}

// ConvertRequest describes a conversion job.
type ConvertRequest struct {
	VideoPath  string  `json:"videoPath"`
	OutputDir  string  `json:"outputDir"`
	Format     string  `json:"format"`
	Quality    int     `json:"quality"`
	FPS        float64 `json:"fps"`
	StartFrame int     `json:"startFrame"`
	EndFrame   int     `json:"endFrame"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Prefix     string  `json:"prefix"`
}

// ProgressEvent is sent to the client via SSE during conversion.
type ProgressEvent struct {
	Type       string   `json:"type"`
	Current    int      `json:"current"`
	Total      int      `json:"total"`
	Percent    float64  `json:"percent"`
	Message    string   `json:"message"`
	OutputPath string   `json:"outputPath,omitempty"`
	Files      []string `json:"files,omitempty"`
}

// DirEntry represents a file or directory in the file browser.
type DirEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size,omitempty"`
}

// BrowseResponse is returned by the directory browser API.
type BrowseResponse struct {
	Current string     `json:"current"`
	Parent  string     `json:"parent"`
	Entries []DirEntry `json:"entries"`
}
