package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type NotebookUpload struct {
	Path        string
	DisplayName string
	MIMEType    string
	Bytes       int64
	Content     io.Reader
	Resumable   bool
}

func (c *Client) UploadNotebookSource(ctx context.Context, upload NotebookUpload) (json.RawMessage, error) {
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid Notebook API URL")
	}
	target, err := url.Parse(c.BaseURL + upload.Path)
	if err != nil {
		return nil, fmt.Errorf("invalid Notebook upload URL")
	}
	if !upload.Resumable {
		query := url.Values{"uploadType": {"media"}}
		if upload.DisplayName != "" {
			query.Set("source.displayName", upload.DisplayName)
		}
		target.RawQuery = query.Encode()
		data, _, err := c.notebookUploadRequest(ctx, target, upload.Content, upload.Bytes, http.Header{
			"Content-Type": {upload.MIMEType},
		}, true)
		return data, err
	}
	metadata, err := json.Marshal(map[string]any{"source": map[string]string{"displayName": upload.DisplayName}})
	if err != nil {
		return nil, err
	}
	_, headers, err := c.notebookUploadRequest(ctx, target, bytes.NewReader(metadata), int64(len(metadata)), http.Header{
		"Content-Type":                        {"application/json"},
		"X-Goog-Upload-Protocol":              {"resumable"},
		"X-Goog-Upload-Command":               {"start"},
		"X-Goog-Upload-Header-Content-Length": {strconv.FormatInt(upload.Bytes, 10)},
		"X-Goog-Upload-Header-Content-Type":   {upload.MIMEType},
	}, true)
	if err != nil {
		return nil, err
	}
	session, err := url.Parse(headers.Get("X-Goog-Upload-URL"))
	if err != nil || session.Scheme != base.Scheme || !strings.EqualFold(session.Host, base.Host) || session.User != nil || session.Fragment != "" {
		return nil, fmt.Errorf("Google returned a missing or foreign upload session URL")
	}
	data, _, err := c.notebookUploadRequest(ctx, session, upload.Content, upload.Bytes, http.Header{
		"Content-Type":          {upload.MIMEType},
		"X-Goog-Upload-Offset":  {"0"},
		"X-Goog-Upload-Command": {"upload, finalize"},
	}, false)
	return data, err
}

func (c *Client) notebookUploadRequest(ctx context.Context, target *url.URL, content io.Reader, length int64, headers http.Header, authenticated bool) (json.RawMessage, http.Header, error) {
	isMedia := headers.Get("X-Goog-Upload-Protocol") != "resumable"
	var allowance time.Duration
	if !c.timeoutExplicit {
		allowance = uploadTransferAllowance(isMedia, int(length))
	}
	if c.HTTPClient.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = c.bindUploadOperationDeadline(ctx, allowance, 0)
		defer cancel()
	}
	if !authenticated {
		ctx = context.WithValue(ctx, notebookUploadSessionKey{}, true)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), content)
	if err != nil {
		return nil, nil, fmt.Errorf("could not prepare the upload request")
	}
	request.Header = headers
	request.Header.Set("Accept", "application/json")
	request.ContentLength = length
	// Never replay an ambiguous upload. A session URL is a credential, and
	// the finalize request uses that URL without a bearer or quota header.
	if authenticated {
		auth, err := c.authHeader(ctx)
		if err != nil {
			return nil, nil, err
		}
		if err := plaintextCredentialError(target, auth != ""); err != nil {
			return nil, nil, err
		}
		if auth != "" {
			request.Header.Set("Authorization", auth)
		}
		if c.Config != nil {
			for key, value := range c.Config.Headers {
				if strings.EqualFold(key, projectHeader) {
					request.Header.Set(projectHeader, value)
					break
				}
			}
		}
	}
	if err := c.limiter.Wait(ctx); err != nil {
		return nil, nil, err
	}
	httpClient := *c.HTTPClient
	if httpClient.Timeout > 0 {
		httpClient.Timeout += allowance
	}
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	response, err := httpClient.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		// url.Error includes the capability-bearing session URL.
		if !authenticated {
			return nil, nil, fmt.Errorf("upload finalization had a transport error; check the notebook before retrying")
		}
		if ue, ok := err.(*url.Error); ok {
			err = ue.Err
		}
		return nil, nil, err
	}
	defer response.Body.Close()
	const maxResponseBytes = 1 << 20
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil || len(body) > maxResponseBytes {
		return nil, nil, fmt.Errorf("could not read the upload response; check the notebook before retrying")
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		message := string(body)
		if !authenticated {
			// Google may echo request details, including the upload URL.
			message = "Google rejected upload finalization; check the notebook before retrying"
		}
		return nil, nil, &APIError{Method: http.MethodPost, Path: "sources:upload", StatusCode: response.StatusCode, Body: message}
	}
	return body, response.Header, nil
}
