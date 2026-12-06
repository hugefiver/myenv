package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const MaxStreamLineBytes = 16 << 20

var connectionsPollInterval = time.Second

func (c *Client) streamJSON(ctx context.Context, endpoint string, decode func([]byte) error) error {
	label := requestLabel(http.MethodGet, endpoint)
	req, err := c.newReq(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("%s: request: %w", label, err)
	}
	streamHTTP := *c.HTTP
	streamHTTP.Timeout = 0
	resp, err := streamHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%s: request: %w", label, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return c.statusError(label, resp)
	}

	reader := bufio.NewReaderSize(resp.Body, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("%s: %w", label, err)
		}
		line, readErr := readStreamLine(reader)
		if len(line) > 0 {
			if err := decode(line); err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
		}
		if readErr != nil {
			return fmt.Errorf("%s: %w", label, readErr)
		}
	}
}

func readStreamLine(reader *bufio.Reader) ([]byte, error) {
	line := make([]byte, 0, 64*1024)
	for {
		fragment, err := reader.ReadSlice('\n')
		bytesBeforeNewline := len(fragment)
		if err == nil && bytesBeforeNewline > 0 {
			bytesBeforeNewline--
		}
		if len(line)+bytesBeforeNewline > MaxStreamLineBytes {
			return nil, fmt.Errorf("stream line exceeds %d bytes", MaxStreamLineBytes)
		}
		line = append(line, fragment...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, err
		}
	}
}

func (c *Client) StreamConnections(ctx context.Context, out chan<- ConnectionsSnapshot) error {
	for {
		delivered := 0
		err := c.streamJSON(ctx, "/connections", func(data []byte) error {
			var snapshot ConnectionsSnapshot
			if err := json.Unmarshal(data, &snapshot); err != nil {
				return fmt.Errorf("decode: %w", err)
			}
			select {
			case out <- snapshot:
				delivered++
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		if delivered == 0 || !errors.Is(err, io.EOF) || ctx.Err() != nil {
			return err
		}
		timer := time.NewTimer(connectionsPollInterval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return fmt.Errorf("GET /connections: %w", ctx.Err())
		case <-timer.C:
		}
	}
}

func (c *Client) StreamLogs(ctx context.Context, level string, out chan<- LogEntry) error {
	return c.streamJSON(ctx, "/logs?level="+level, func(data []byte) error {
		var entry LogEntry
		if err := json.Unmarshal(data, &entry); err != nil {
			return fmt.Errorf("decode: %w", err)
		}
		select {
		case out <- entry:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
}

func (c *Client) StreamTraffic(ctx context.Context, out chan<- Traffic) error {
	return c.streamJSON(ctx, "/traffic", func(data []byte) error {
		var traffic Traffic
		if err := json.Unmarshal(data, &traffic); err != nil {
			return fmt.Errorf("decode: %w", err)
		}
		select {
		case out <- traffic:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
}

func (c *Client) StreamMemory(ctx context.Context, out chan<- Memory) error {
	return c.streamJSON(ctx, "/memory", func(data []byte) error {
		var mem Memory
		if err := json.Unmarshal(data, &mem); err != nil {
			return fmt.Errorf("decode: %w", err)
		}
		select {
		case out <- mem:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
}
