package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultOllamaBaseURL = "http://127.0.0.1:11434"
	defaultOllamaModel   = "nomic-embed-text"

	defaultOpenAIBaseURL = "https://api.openai.com/v1"
	defaultOpenAIModel   = "text-embedding-3-small"

	defaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"
	defaultGeminiModel   = "text-embedding-004"

	maxResponseBytes = 32 << 20 // 32 MiB
	maxErrorSnippet  = 512
)

var errEndpointNotFound = errors.New("endpoint not found")

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second}
}

// OllamaEmbedder calls an Ollama server (/api/embed with fallback to /api/embeddings).
type OllamaEmbedder struct {
	baseURL       string
	model         string
	requestedDims int
	observedDims  atomic.Int64
	client        *http.Client
}

// NewOllamaEmbedder creates an Embedder backed by an Ollama HTTP endpoint.
func NewOllamaEmbedder(baseURL, model string, dimensions int) *OllamaEmbedder {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultOllamaBaseURL
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultOllamaModel
	}
	if dimensions < 0 {
		dimensions = 0
	}
	return &OllamaEmbedder{
		baseURL:       baseURL,
		model:         model,
		requestedDims: dimensions,
		client:        newHTTPClient(),
	}
}

// Provider returns "ollama".
func (e *OllamaEmbedder) Provider() string { return "ollama" }

// Model returns the configured Ollama embedding model.
func (e *OllamaEmbedder) Model() string { return e.model }

// Dimensions returns the configured or observed embedding dimensionality.
func (e *OllamaEmbedder) Dimensions() int {
	if e.requestedDims > 0 {
		return e.requestedDims
	}
	if obs := e.observedDims.Load(); obs > 0 {
		return int(obs)
	}
	return 768
}

// Embed computes a normalized embedding for a single text via Ollama.
func (e *OllamaEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	vecs, err := e.EmbedBatch(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("ollama: expected 1 embedding, got %d", len(vecs))
	}
	return vecs[0], nil
}

// EmbedBatch computes normalized embeddings for texts via Ollama /api/embed,
// falling back to /api/embeddings if the server returns 404.
func (e *OllamaEmbedder) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	if len(texts) == 0 {
		return [][]float32{}, nil
	}

	reqBody := struct {
		Model      string   `json:"model"`
		Input      []string `json:"input"`
		Dimensions int      `json:"dimensions,omitempty"`
	}{
		Model:      e.model,
		Input:      texts,
		Dimensions: e.requestedDims,
	}

	var resp struct {
		Embeddings [][]float32 `json:"embeddings"`
		Embedding  []float32   `json:"embedding"`
		Error      string      `json:"error,omitempty"`
	}

	err := doJSONPost(ctx, e.client, e.baseURL+"/api/embed", nil, reqBody, &resp)
	if errors.Is(err, errEndpointNotFound) {
		return e.embedLegacy(ctx, texts)
	}
	if err != nil {
		return nil, fmt.Errorf("ollama: %w", err)
	}
	if resp.Error != "" {
		return nil, fmt.Errorf("ollama: %s", resp.Error)
	}

	rawVecs := resp.Embeddings
	if len(rawVecs) == 0 && len(resp.Embedding) > 0 && len(texts) == 1 {
		rawVecs = [][]float32{resp.Embedding}
	}
	if len(rawVecs) != len(texts) {
		return nil, fmt.Errorf("ollama: expected %d embeddings, got %d", len(texts), len(rawVecs))
	}

	out := make([][]float32, len(rawVecs))
	for i, raw := range rawVecs {
		vec, err := finalizeVector(raw, e.requestedDims, &e.observedDims)
		if err != nil {
			return nil, fmt.Errorf("ollama[%d]: %w", i, err)
		}
		out[i] = vec
	}
	return out, nil
}

func (e *OllamaEmbedder) embedLegacy(ctx context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		if err := checkContext(ctx); err != nil {
			return nil, err
		}
		reqBody := struct {
			Model  string `json:"model"`
			Prompt string `json:"prompt"`
		}{
			Model:  e.model,
			Prompt: text,
		}
		var resp struct {
			Embedding []float32 `json:"embedding"`
			Error     string    `json:"error,omitempty"`
		}
		if err := doJSONPost(ctx, e.client, e.baseURL+"/api/embeddings", nil, reqBody, &resp); err != nil {
			return nil, fmt.Errorf("ollama legacy: %w", err)
		}
		if resp.Error != "" {
			return nil, fmt.Errorf("ollama legacy: %s", resp.Error)
		}
		vec, err := finalizeVector(resp.Embedding, e.requestedDims, &e.observedDims)
		if err != nil {
			return nil, fmt.Errorf("ollama legacy[%d]: %w", i, err)
		}
		out[i] = vec
	}
	return out, nil
}

// OpenAIEmbedder calls the OpenAI /embeddings endpoint (or compatible proxy).
type OpenAIEmbedder struct {
	baseURL       string
	apiKey        string
	model         string
	requestedDims int
	observedDims  atomic.Int64
	client        *http.Client
}

// NewOpenAIEmbedder creates an Embedder targeting OpenAI's embeddings API.
func NewOpenAIEmbedder(baseURL, apiKey, model string, dimensions int) *OpenAIEmbedder {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultOpenAIBaseURL
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultOpenAIModel
	}
	if dimensions < 0 {
		dimensions = 0
	}
	return &OpenAIEmbedder{
		baseURL:       baseURL,
		apiKey:        apiKey,
		model:         model,
		requestedDims: dimensions,
		client:        newHTTPClient(),
	}
}

// Provider returns "openai".
func (e *OpenAIEmbedder) Provider() string { return "openai" }

// Model returns the configured OpenAI embedding model.
func (e *OpenAIEmbedder) Model() string { return e.model }

// Dimensions returns the configured, observed, or model-default dimensionality.
func (e *OpenAIEmbedder) Dimensions() int {
	if e.requestedDims > 0 {
		return e.requestedDims
	}
	if obs := e.observedDims.Load(); obs > 0 {
		return int(obs)
	}
	if strings.Contains(e.model, "large") {
		return 3072
	}
	return 1536
}

// Embed computes a normalized embedding for a single text via OpenAI.
func (e *OpenAIEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	vecs, err := e.EmbedBatch(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("openai: expected 1 embedding, got %d", len(vecs))
	}
	return vecs[0], nil
}

// EmbedBatch computes normalized embeddings for texts via OpenAI /embeddings.
func (e *OpenAIEmbedder) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	if len(texts) == 0 {
		return [][]float32{}, nil
	}
	if e.apiKey == "" && e.baseURL == defaultOpenAIBaseURL {
		return nil, errors.New("openai: API key is required (set Config.APIKey or OPENAI_API_KEY)")
	}

	reqBody := struct {
		Model      string   `json:"model"`
		Input      []string `json:"input"`
		Dimensions int      `json:"dimensions,omitempty"`
	}{
		Model:      e.model,
		Input:      texts,
		Dimensions: e.requestedDims,
	}

	var headers map[string]string
	if e.apiKey != "" {
		headers = map[string]string{"Authorization": "Bearer " + e.apiKey}
	}

	var resp struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Error *struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"error,omitempty"`
	}

	if err := doJSONPost(ctx, e.client, e.baseURL+"/embeddings", headers, reqBody, &resp); err != nil {
		return nil, fmt.Errorf("openai: %w", err)
	}
	if resp.Error != nil && resp.Error.Message != "" {
		return nil, fmt.Errorf("openai: %s", resp.Error.Message)
	}
	if len(resp.Data) != len(texts) {
		return nil, fmt.Errorf("openai: expected %d embeddings, got %d", len(texts), len(resp.Data))
	}

	// Respect response index ordering when distinct indices are provided; otherwise preserve order.
	ordered := make([][]float32, len(texts))
	useIndices := true
	seenIdx := make([]bool, len(texts))
	for _, item := range resp.Data {
		if item.Index < 0 || item.Index >= len(texts) || seenIdx[item.Index] {
			useIndices = false
			break
		}
		seenIdx[item.Index] = true
	}

	for i, item := range resp.Data {
		vec, err := finalizeVector(item.Embedding, e.requestedDims, &e.observedDims)
		if err != nil {
			return nil, fmt.Errorf("openai[%d]: %w", i, err)
		}
		if useIndices {
			ordered[item.Index] = vec
		} else {
			ordered[i] = vec
		}
	}

	return ordered, nil
}

// GeminiEmbedder calls the Google Gemini Generative Language embedding endpoints.
type GeminiEmbedder struct {
	baseURL       string
	apiKey        string
	model         string
	requestedDims int
	observedDims  atomic.Int64
	client        *http.Client
}

// NewGeminiEmbedder creates an Embedder targeting Google Gemini's embedding API.
func NewGeminiEmbedder(baseURL, apiKey, model string, dimensions int) *GeminiEmbedder {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultGeminiBaseURL
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	}
	model = strings.TrimSpace(model)
	model = strings.TrimPrefix(model, "models/")
	if model == "" {
		model = defaultGeminiModel
	}
	if dimensions < 0 {
		dimensions = 0
	}
	return &GeminiEmbedder{
		baseURL:       baseURL,
		apiKey:        apiKey,
		model:         model,
		requestedDims: dimensions,
		client:        newHTTPClient(),
	}
}

// Provider returns "gemini".
func (e *GeminiEmbedder) Provider() string { return "gemini" }

// Model returns the configured Gemini embedding model.
func (e *GeminiEmbedder) Model() string { return e.model }

// Dimensions returns the configured or observed embedding dimensionality.
func (e *GeminiEmbedder) Dimensions() int {
	if e.requestedDims > 0 {
		return e.requestedDims
	}
	if obs := e.observedDims.Load(); obs > 0 {
		return int(obs)
	}
	return 768
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiEmbedRequest struct {
	Model                string        `json:"model,omitempty"`
	Content              geminiContent `json:"content"`
	OutputDimensionality int           `json:"outputDimensionality,omitempty"`
}

// Embed computes a normalized embedding for a single text via Gemini :embedContent.
func (e *GeminiEmbedder) Embed(ctx context.Context, text string) ([]float32, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	if e.apiKey == "" && e.baseURL == defaultGeminiBaseURL {
		return nil, errors.New("gemini: API key is required (set Config.APIKey or GEMINI_API_KEY)")
	}

	endpoint := e.endpoint("embedContent")
	headers := e.headers()
	reqBody := geminiEmbedRequest{
		Model:                "models/" + e.model,
		Content:              geminiContent{Parts: []geminiPart{{Text: text}}},
		OutputDimensionality: e.requestedDims,
	}

	var resp struct {
		Embedding *struct {
			Values []float32 `json:"values"`
		} `json:"embedding"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error,omitempty"`
	}

	if err := doJSONPost(ctx, e.client, endpoint, headers, reqBody, &resp); err != nil {
		return nil, fmt.Errorf("gemini: %w", err)
	}
	if resp.Error != nil && resp.Error.Message != "" {
		return nil, fmt.Errorf("gemini: %s", resp.Error.Message)
	}
	if resp.Embedding == nil {
		return nil, errors.New("gemini: missing embedding object in response")
	}

	vec, err := finalizeVector(resp.Embedding.Values, e.requestedDims, &e.observedDims)
	if err != nil {
		return nil, fmt.Errorf("gemini: %w", err)
	}
	return vec, nil
}

// EmbedBatch computes normalized embeddings via Gemini :batchEmbedContents,
// falling back to sequential :embedContent calls if batching is not supported (404).
func (e *GeminiEmbedder) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if err := checkContext(ctx); err != nil {
		return nil, err
	}
	if len(texts) == 0 {
		return [][]float32{}, nil
	}
	if len(texts) == 1 {
		vec, err := e.Embed(ctx, texts[0])
		if err != nil {
			return nil, err
		}
		return [][]float32{vec}, nil
	}
	if e.apiKey == "" && e.baseURL == defaultGeminiBaseURL {
		return nil, errors.New("gemini: API key is required (set Config.APIKey or GEMINI_API_KEY)")
	}

	requests := make([]geminiEmbedRequest, len(texts))
	for i, text := range texts {
		requests[i] = geminiEmbedRequest{
			Model:                "models/" + e.model,
			Content:              geminiContent{Parts: []geminiPart{{Text: text}}},
			OutputDimensionality: e.requestedDims,
		}
	}

	reqBody := struct {
		Requests []geminiEmbedRequest `json:"requests"`
	}{
		Requests: requests,
	}

	var resp struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error,omitempty"`
	}

	err := doJSONPost(ctx, e.client, e.endpoint("batchEmbedContents"), e.headers(), reqBody, &resp)
	if errors.Is(err, errEndpointNotFound) {
		out := make([][]float32, len(texts))
		for i, text := range texts {
			vec, singleErr := e.Embed(ctx, text)
			if singleErr != nil {
				return nil, singleErr
			}
			out[i] = vec
		}
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gemini batch: %w", err)
	}
	if resp.Error != nil && resp.Error.Message != "" {
		return nil, fmt.Errorf("gemini batch: %s", resp.Error.Message)
	}
	if len(resp.Embeddings) != len(texts) {
		return nil, fmt.Errorf("gemini batch: expected %d embeddings, got %d", len(texts), len(resp.Embeddings))
	}

	out := make([][]float32, len(resp.Embeddings))
	for i, item := range resp.Embeddings {
		vec, err := finalizeVector(item.Values, e.requestedDims, &e.observedDims)
		if err != nil {
			return nil, fmt.Errorf("gemini batch[%d]: %w", i, err)
		}
		out[i] = vec
	}
	return out, nil
}

func (e *GeminiEmbedder) endpoint(action string) string {
	u := fmt.Sprintf("%s/models/%s:%s", e.baseURL, url.PathEscape(e.model), action)
	if e.apiKey != "" {
		u += "?key=" + url.QueryEscape(e.apiKey)
	}
	return u
}

func (e *GeminiEmbedder) headers() map[string]string {
	if e.apiKey == "" {
		return nil
	}
	return map[string]string{"x-goog-api-key": e.apiKey}
}

func checkContext(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func doJSONPost(ctx context.Context, client *http.Client, endpoint string, headers map[string]string, reqPayload any, respPayload any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: HTTP 404: %s", errEndpointNotFound, truncateSnippet(raw))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateSnippet(raw))
	}

	if err := json.Unmarshal(raw, respPayload); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func truncateSnippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > maxErrorSnippet {
		return s[:maxErrorSnippet] + "..."
	}
	return s
}

func finalizeVector(raw []float32, requestedDims int, observedDims *atomic.Int64) ([]float32, error) {
	if len(raw) == 0 {
		return nil, errors.New("empty embedding vector returned")
	}
	for _, v := range raw {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return nil, errors.New("non-finite value in embedding vector")
		}
	}

	if requestedDims > 0 {
		if len(raw) != requestedDims {
			raw = projectVector(raw, requestedDims)
		}
		return Normalize(raw), nil
	}

	observedDims.Store(int64(len(raw)))
	return Normalize(raw), nil
}

// projectVector deterministically projects an embedding vector to targetDims
// using signed sparse random projection when a provider returns a different width.
func projectVector(v []float32, targetDims int) []float32 {
	if targetDims <= 0 || len(v) == targetDims {
		return Normalize(v)
	}

	acc := make([]float64, targetDims)
	probes := 3
	if targetDims < 3 {
		probes = 1
	}

	for srcIdx, val := range v {
		if val == 0 {
			continue
		}
		for p := 0; p < probes; p++ {
			var key [16]byte
			key[0] = byte(srcIdx)
			key[1] = byte(srcIdx >> 8)
			key[2] = byte(srcIdx >> 16)
			key[3] = byte(srcIdx >> 24)
			key[4] = byte(p)

			hb := fnv.New64a()
			_, _ = hb.Write([]byte("pb"))
			_, _ = hb.Write(key[:5])
			bucket := int(hb.Sum64() % uint64(targetDims))

			hs := fnv.New64a()
			_, _ = hs.Write([]byte("ps"))
			_, _ = hs.Write(key[:5])
			sign := 1.0
			if hs.Sum64()&1 == 1 {
				sign = -1.0
			}

			acc[bucket] += float64(val) * sign
		}
	}

	out := make([]float32, targetDims)
	for i, x := range acc {
		out[i] = float32(x)
	}
	return Normalize(out)
}
