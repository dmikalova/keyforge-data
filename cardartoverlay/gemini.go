package cardartoverlay

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const geminiAPI = "https://generativelanguage.googleapis.com"

// Gemini is a client of the Gemini image API.
type Gemini struct {
	Key        string
	Model      string // for example gemini-nano-banana-3
	Size       string // 1K, 2K or 4K
	Thinking   string // a thinking level, or "" for the default
	Background string // TRANSPARENT for a transparent background, or "" for the default
	HTTP       *http.Client
	Base       string // the API root; "" is geminiAPI
}

// Request is one stateless image request: a brief and its images.
type Request struct {
	Key    string // a name for the batch
	Prompt string
	Images [][]byte // PNG
	Aspect string   // the aspect ratio of the reply; "" is the sheet aspect
}

// Result is the reply to one request.
type Result struct {
	Key    string
	Images [][]byte
	Text   string
	Usage  jsontext.Value
	Err    string
}

type gPart struct {
	Text       string   `json:"text,omitempty"`
	InlineData *gInline `json:"inlineData,omitempty"`
	FileData   *gFile   `json:"fileData,omitempty"`
}

type gInline struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type gFile struct {
	MimeType string `json:"mimeType"`
	FileURI  string `json:"fileUri"`
}

type gResponse struct {
	Candidates []struct {
		Content struct {
			Parts []gPart `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata jsontext.Value `json:"usageMetadata"`
}

func (g *Gemini) base() string {
	if g.Base != "" {
		return g.Base
	}
	return geminiAPI
}

func (g *Gemini) do(
	ctx context.Context,
	method, url string,
	body []byte,
	hdr map[string]string,
) (http.Header, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("x-goog-api-key", g.Key)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := g.HTTP.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf(
			"%s %s: HTTP %d: %.500s",
			method,
			strings.TrimPrefix(url, g.base()),
			resp.StatusCode,
			out,
		)
	}
	return resp.Header, out, nil
}

// upload puts one PNG in the Files API and returns its URI. A batch takes
// images by URI: inline images make the request too large.
func (g *Gemini) upload(ctx context.Context, name string, b []byte) (string, error) {
	meta, err := json.Marshal(map[string]any{"file": map[string]string{"display_name": name}})
	if err != nil {
		return "", err
	}
	h, _, err := g.do(
		ctx,
		http.MethodPost,
		g.base()+"/upload/v1beta/files",
		meta,
		map[string]string{
			"X-Goog-Upload-Protocol":              "resumable",
			"X-Goog-Upload-Command":               "start",
			"X-Goog-Upload-Header-Content-Length": strconv.Itoa(len(b)),
			"X-Goog-Upload-Header-Content-Type":   "image/png",
			"Content-Type":                        "application/json",
		},
	)
	if err != nil {
		return "", err
	}
	_, out, err := g.do(ctx, http.MethodPost, h.Get("X-Goog-Upload-URL"), b, map[string]string{
		"X-Goog-Upload-Offset":  "0",
		"X-Goog-Upload-Command": "upload, finalize",
	})
	if err != nil {
		return "", err
	}
	var r struct {
		File struct {
			URI string `json:"uri"`
		} `json:"file"`
	}
	if err := json.Unmarshal(out, &r); err != nil || r.File.URI == "" {
		return "", fmt.Errorf("upload %s: %v %.300s", name, err, out)
	}
	return r.File.URI, nil
}

// body is the generateContent body of r. With byURI, the images go to the
// Files API first.
func (g *Gemini) body(ctx context.Context, r Request, byURI bool) (map[string]any, error) {
	parts := []gPart{{Text: r.Prompt}}
	for i, b := range r.Images {
		if !byURI {
			parts = append(
				parts,
				gPart{
					InlineData: &gInline{
						MimeType: "image/png",
						Data:     base64.StdEncoding.EncodeToString(b),
					},
				},
			)
			continue
		}
		uri, err := g.upload(ctx, fmt.Sprintf("%s-%d.png", r.Key, i+1), b)
		if err != nil {
			return nil, err
		}
		parts = append(parts, gPart{FileData: &gFile{MimeType: "image/png", FileURI: uri}})
	}
	aspect := r.Aspect
	if aspect == "" {
		aspect = sheetAspect
	}
	imageConfig := map[string]string{"aspectRatio": aspect, "imageSize": g.Size}
	if g.Background != "" {
		imageConfig["background"] = g.Background
	}
	gen := map[string]any{
		"responseModalities": []string{"IMAGE"},
		"imageConfig":        imageConfig,
	}
	if g.Thinking != "" {
		gen["thinkingConfig"] = map[string]string{"thinkingLevel": g.Thinking}
	}
	return map[string]any{
		"contents":         []map[string]any{{"role": "user", "parts": parts}},
		"generationConfig": gen,
	}, nil
}

func result(key string, r gResponse) Result {
	res := Result{Key: key, Usage: r.UsageMetadata}
	for _, c := range r.Candidates {
		for _, p := range c.Content.Parts {
			if p.InlineData == nil {
				res.Text += p.Text
				continue
			}
			b, err := base64.StdEncoding.DecodeString(p.InlineData.Data)
			if err != nil {
				res.Err = err.Error()
				continue
			}
			res.Images = append(res.Images, b)
		}
		if len(res.Images) == 0 && res.Err == "" {
			res.Err = "no image, finish reason " + c.FinishReason
		}
	}
	return res
}

// Generate sends one request and waits for the reply.
func (g *Gemini) Generate(ctx context.Context, r Request) (Result, error) {
	b, err := g.body(ctx, r, false)
	if err != nil {
		return Result{}, err
	}
	body, err := json.Marshal(b)
	if err != nil {
		return Result{}, err
	}
	_, out, err := g.do(
		ctx,
		http.MethodPost,
		g.base()+"/v1beta/models/"+g.Model+":generateContent",
		body,
		map[string]string{"Content-Type": "application/json"},
	)
	if err != nil {
		return Result{}, err
	}
	var resp gResponse
	if err := json.Unmarshal(out, &resp, json.RejectUnknownMembers(false)); err != nil {
		return Result{}, err
	}
	return result(r.Key, resp), nil
}

// Submit sends the requests as one batch (half the price) and returns the
// batch name.
func (g *Gemini) Submit(ctx context.Context, name string, rs []Request) (string, error) {
	var reqs []map[string]any
	for _, r := range rs {
		b, err := g.body(ctx, r, true)
		if err != nil {
			return "", err
		}
		reqs = append(
			reqs,
			map[string]any{"request": b, "metadata": map[string]string{"key": r.Key}},
		)
	}
	body, err := json.Marshal(map[string]any{"batch": map[string]any{
		"display_name": name,
		"input_config": map[string]any{"requests": map[string]any{"requests": reqs}},
	}})
	if err != nil {
		return "", err
	}
	_, out, err := g.do(
		ctx,
		http.MethodPost,
		g.base()+"/v1beta/models/"+g.Model+":batchGenerateContent",
		body,
		map[string]string{"Content-Type": "application/json"},
	)
	if err != nil {
		return "", err
	}
	var op struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(out, &op, json.RejectUnknownMembers(false)); err != nil {
		return "", err
	}
	return op.Name, nil
}

type batchState struct {
	Done     bool           `json:"done"`
	Error    jsontext.Value `json:"error"`
	Metadata struct {
		State string `json:"state"`
	} `json:"metadata"`
	Response struct {
		InlinedResponses struct {
			InlinedResponses []struct {
				Response gResponse      `json:"response"`
				Error    jsontext.Value `json:"error"`
				Metadata struct {
					Key string `json:"key"`
				} `json:"metadata"`
			} `json:"inlinedResponses"`
		} `json:"inlinedResponses"`
	} `json:"response"`
}

// Wait polls a batch every interval until it is done, and returns its
// results. progress gets the state at each poll.
func (g *Gemini) Wait(
	ctx context.Context,
	name string,
	every time.Duration,
	progress func(string),
) ([]Result, error) {
	for {
		_, out, err := g.do(ctx, http.MethodGet, g.base()+"/v1beta/"+name, nil, nil)
		if err != nil {
			return nil, err
		}
		var b batchState
		if err := json.Unmarshal(out, &b, json.RejectUnknownMembers(false)); err != nil {
			return nil, err
		}
		progress(b.Metadata.State)
		if b.Done {
			if len(b.Error) > 0 {
				return nil, fmt.Errorf("batch %s: %s", b.Metadata.State, b.Error)
			}
			var res []Result
			for _, r := range b.Response.InlinedResponses.InlinedResponses {
				x := result(r.Metadata.Key, r.Response)
				if len(r.Error) > 0 {
					x.Err = string(r.Error)
				}
				res = append(res, x)
			}
			return res, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(every):
		}
	}
}
