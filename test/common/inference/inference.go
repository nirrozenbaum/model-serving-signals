/*
Copyright The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package inference sends inference requests to a model server, for the tests.
package inference

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	chatCompletionsPath = "/v1/chat/completions"
	prompt              = "hello"

	// Server-sent events of a streaming chat completion: each event is a "data:" line, and "[DONE]" ends the stream.
	eventPrefix = "data:"
	eventDone   = "[DONE]"
)

// Client sends chat completion requests to the OpenAI-compatible API of a model server.
type Client struct {
	httpClient         *http.Client
	chatCompletionsURL string
	model              string
}

// NewClient returns a client for the model served at http://host:port, sending its requests through httpClient.
func NewClient(httpClient *http.Client, host string, port int, model string) *Client {
	u := url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(port)), Path: chatCompletionsPath}
	return &Client{httpClient: httpClient, chatCompletionsURL: u.String(), model: model}
}

// Complete sends a single chat completion request and waits for the whole response.
func (c *Client) Complete(ctx context.Context, maxTokens int) error {
	resp, err := c.send(ctx, maxTokens, false)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return fmt.Errorf("read response from %s: %w", c.chatCompletionsURL, err)
	}
	return nil
}

// Stream sends a single streaming chat completion request and waits for the stream to end.
// It returns how long the first generated text took to arrive.
func (c *Client) Stream(ctx context.Context, maxTokens int) (time.Duration, error) {
	start := time.Now()
	resp, err := c.send(ctx, maxTokens, true)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	var firstText time.Duration
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		event, ok := strings.CutPrefix(scanner.Text(), eventPrefix)
		if !ok {
			continue
		}
		event = strings.TrimSpace(event)
		if event == eventDone {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
					// Reasoning models generate their reasoning before the content.
					ReasoningContent string `json:"reasoning_content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(event), &chunk); err != nil {
			return 0, fmt.Errorf("decode stream event from %s: %w", c.chatCompletionsURL, err)
		}
		if firstText == 0 && len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content+chunk.Choices[0].Delta.ReasoningContent != "" {
			firstText = time.Since(start)
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("read stream from %s: %w", c.chatCompletionsURL, err)
	}
	if firstText == 0 {
		return 0, errors.New("stream from " + c.chatCompletionsURL + " ended without generated text")
	}
	return firstText, nil
}

// send posts a chat completion request and returns the response once the server answered with HTTP 200.
func (c *Client) send(ctx context.Context, maxTokens int, stream bool) (*http.Response, error) {
	body, err := json.Marshal(map[string]any{
		"model":      c.model,
		"messages":   []map[string]string{{"role": "user", "content": prompt}},
		"max_tokens": maxTokens,
		"stream":     stream,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal chat completion request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.chatCompletionsURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("unexpected status %s from %s", resp.Status, c.chatCompletionsURL)
	}
	return resp, nil
}
