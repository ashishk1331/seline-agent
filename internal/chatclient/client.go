package chatclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/ashishk1331/seline-agent/internal/config"
	"github.com/ashishk1331/seline-agent/internal/logging"
	"github.com/ashishk1331/seline-agent/internal/types"
)

const DefaultModelAlias = "seline/default"

type HTTPStatusError struct {
	Code int
	Body string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("gateway returned status %d", e.Code)
}

type Client struct {
	cfg    *config.Config
	url    string
	token  string
	tools  []map[string]any
	client *http.Client
}

func NewClient(cfg *config.Config, toolsPayload []map[string]any) *Client {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout: 10 * time.Second,
		}).DialContext,
		ResponseHeaderTimeout: 60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	}
	return &Client{
		cfg:    cfg,
		url:    cfg.GatewayChatURL(),
		token:  cfg.AIGatewayToken,
		tools:  toolsPayload,
		client: &http.Client{Transport: transport},
	}
}

func (r *Client) payload(messages []types.Message) map[string]any {
	return map[string]any{
		"model":       DefaultModelAlias,
		"max_tokens":  r.cfg.MaxTokens,
		"temperature": r.cfg.Temperature,
		"messages":    messages,
		"tools":       r.tools,
	}
}

func (r *Client) Complete(ctx context.Context, messages []types.Message) (*types.CompletionResponse, error) {
	body, err := json.Marshal(r.payload(messages))
	if err != nil {
		return nil, err
	}

	rctx, cancel := context.WithTimeout(ctx, 70*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(rctx, http.MethodPost, r.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		logging.Log.Error("API request failed", "status", resp.StatusCode, "body", string(respBody))
		return nil, &HTTPStatusError{Code: resp.StatusCode, Body: string(respBody)}
	}

	var data types.CompletionResponse
	if err := json.Unmarshal(respBody, &data); err != nil {
		return nil, err
	}
	return &data, nil
}

func (r *Client) Close() {
	r.client.CloseIdleConnections()
}
