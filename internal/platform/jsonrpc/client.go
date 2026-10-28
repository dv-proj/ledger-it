package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Client — HTTP-клиент JSON-RPC. Прикладные ошибки возвращаются как *Error.
type Client struct {
	url  string
	http *http.Client
	seq  atomic.Int64
}

// NewClient создаёт клиента для url (например http://127.0.0.1:8080/rpc); hc == nil → http.DefaultClient.
func NewClient(url string, hc *http.Client) *Client {
	if hc == nil {
		hc = http.DefaultClient
	}
	return &Client{url: url, http: hc}
}

// Call вызывает метод: in кодируется в params, результат разбирается в out.
func (c *Client) Call(ctx context.Context, method string, in, out proto.Message) error {
	params, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(in)
	if err != nil {
		return fmt.Errorf("jsonrpc: marshal params: %w", err)
	}
	body, err := json.Marshal(map[string]any{
		"jsonrpc": version, "id": c.seq.Add(1), "method": method, "params": json.RawMessage(params),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	httpResp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("jsonrpc: %w", err)
	}
	defer httpResp.Body.Close()
	data, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return fmt.Errorf("jsonrpc: read response: %w", err)
	}
	var resp response
	if err = json.Unmarshal(data, &resp); err != nil {
		return fmt.Errorf("jsonrpc: http %d: bad response: %w", httpResp.StatusCode, err)
	}
	if resp.Error != nil {
		return resp.Error
	}
	if err = (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(resp.Result, out); err != nil {
		return fmt.Errorf("jsonrpc: unmarshal result: %w", err)
	}
	return nil
}
