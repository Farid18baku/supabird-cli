package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const defaultAPIURL = "https://api.supabird.io/v1"

// Client talks to the SupaBird REST API.
type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
	// Sleep is replaced in tests so retries and polling don't wait.
	Sleep func(time.Duration)
}

// APIError is a non-2xx answer from the API.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	switch {
	case e.Status == 402:
		return "SupaBird Pro or trial needed (" + orDefault(e.Code, "plan_required") + "). Start a free trial at https://x.supabird.io"
	case e.Status == 401:
		return "the API key was not accepted (" + orDefault(e.Code, "invalid_api_key") + "). Run `supabird login` with a key from the app: Profile -> API & Apps"
	}
	if e.Message != "" {
		return fmt.Sprintf("%s (HTTP %d, %s)", e.Message, e.Status, orDefault(e.Code, "error"))
	}
	return fmt.Sprintf("HTTP %d %s", e.Status, e.Code)
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// Do sends one request and decodes a JSON answer into out (may be nil).
// A 429 is retried up to 3 times, waiting for Retry-After. It returns the HTTP status.
func (c *Client) Do(method, path string, query url.Values, body any, out any) (int, error) {
	var payload []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		payload = b
	}
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	sleep := c.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequest(method, u, bytes.NewReader(payload))
		if err != nil {
			return 0, err
		}
		req.Header.Set("Authorization", "Bearer "+c.Key)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "supabird-cli/"+version)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := hc.Do(req)
		if err != nil {
			return 0, err
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == 429 && attempt < 3 {
			wait := 5
			if n, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && n >= 0 {
				wait = n
			}
			sleep(time.Duration(wait) * time.Second)
			continue
		}
		if resp.StatusCode >= 400 {
			var e struct {
				Error   string `json:"error"`
				Message string `json:"message"`
			}
			_ = json.Unmarshal(raw, &e)
			ae := &APIError{Status: resp.StatusCode, Code: e.Error, Message: e.Message}
			if resp.StatusCode == 429 {
				ae.Message = "rate limited: too many requests, try again in a minute"
			}
			return resp.StatusCode, ae
		}
		if out != nil && len(raw) > 0 {
			if err := json.Unmarshal(raw, out); err != nil {
				return resp.StatusCode, fmt.Errorf("unexpected answer from the API: %v", err)
			}
		}
		return resp.StatusCode, nil
	}
}

// Job is the answer of GET /v1/jobs/{id}.
type Job struct {
	ID     string          `json:"id"`
	Status string          `json:"status"`
	Posts  []IdeaPost      `json:"posts"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
	Http   int             `json:"http_status"`
}

type IdeaPost struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

// WaitJob polls a job until it is completed or failed (about 5 minutes at most).
func (c *Client) WaitJob(id string) (*Job, error) {
	sleep := c.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	for i := 0; i < 150; i++ {
		var j Job
		if _, err := c.Do("GET", "/jobs/"+url.PathEscape(id), nil, nil, &j); err != nil {
			return nil, err
		}
		switch j.Status {
		case "completed":
			return &j, nil
		case "failed":
			return &j, errors.New("the job failed: " + string(j.Error))
		}
		sleep(2 * time.Second)
	}
	return nil, errors.New("the job is still running after 5 minutes; check it later with job id " + id)
}
