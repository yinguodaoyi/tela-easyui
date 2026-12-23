package serve

import "time"

type Health struct {
	OK         bool   `json:"ok"`
	Status     string `json:"status"`
	Ready      bool   `json:"ready"`
	Stage      string `json:"stage"`
	VRAMFreeMB int    `json:"vram_free_mb"`
}

type ModelsResponse struct {
	Data []Model `json:"data"`
}

type Model struct {
	ID     string `json:"id"`
	Object string `json:"object"`
}

type ImageGenerationRequest struct {
	Model          string `json:"model"`
	Prompt         string `json:"prompt"`
	Size           string `json:"size,omitempty"`
	Seed           int    `json:"seed,omitempty"`
	ResponseFormat string `json:"response_format,omitempty"`
}

type ImageGenerationResponse struct {
	Data []ImageData `json:"data"`
}

type ImageData struct {
	B64JSON string `json:"b64_json"`
}

type VideoCreateRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Size   string `json:"size,omitempty"`
	Frames int    `json:"frames,omitempty"`
	Seed   int    `json:"seed,omitempty"`
}

type VideoJob struct {
	ID     string `json:"id"`
	Object string `json:"object"`
	Status string `json:"status"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type DeleteResponse struct {
	Deleted bool   `json:"deleted"`
	ID      string `json:"id"`
	Object  string `json:"object"`
}

type Endpoint struct {
	BaseURL string
}

type StartOptions struct {
	Exe        string
	WorkDir    string
	Env        []string
	Listen     string
	ModelsDir  string
	Checkpoint string
	MaxQueue   int
	JobTTL     time.Duration
	ExtraArgs  []string
}

type ServeCapabilities struct {
	HasHealth           bool
	HasModels           bool
	HasImageGenerations bool
	HasVideoJobs        bool
	HasVideoDelete      bool
	SupportsUpscale     bool
	SupportsImageEdits  bool
}
