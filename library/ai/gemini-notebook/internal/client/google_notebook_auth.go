package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mvanhorn/printing-press-library/library/ai/gemini-notebook/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/ai/gemini-notebook/internal/config"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const (
	notebookReadScope = "https://www.googleapis.com/auth/notebook.readonly"
	projectHeader     = "X-Goog-User-Project"
)

var ErrNotebookADC = errors.New("Gemini Notebook OAuth credentials")

type notebookUploadSessionKey struct{}

type notebookTransport struct {
	next           http.RoundTripper
	allowADC       bool
	project        string
	storeScope     string
	scopePinned    bool
	credentialOnce sync.Once
	credentials    *google.Credentials
	quotaProject   string
	problem        error
}

func newNotebookTransport(next http.RoundTripper, allowADC bool) *notebookTransport {
	if next == nil {
		next = http.DefaultTransport
	}
	return &notebookTransport{
		next:     next,
		allowADC: allowADC,
		project:  strings.TrimSpace(cliutil.EnvOverride("GEMINI_NOTEBOOK_QUOTA_PROJECT")),
	}
}

// PinNotebookADCStoreScope ensures the credentials used for an API request
// match the local database selected earlier in the same CLI invocation.
func (c *Client) PinNotebookADCStoreScope(identity string) {
	if t, ok := c.HTTPClient.Transport.(*notebookTransport); ok && t.allowADC {
		t.storeScope = identity
		t.scopePinned = true
	}
}

func (t *notebookTransport) loadADC(ctx context.Context) {
	raw, err := config.ReadNotebookADCFile()
	if err != nil {
		t.problem = fmt.Errorf("%w: sign in with gcloud auth application-default login or set GEMINI_NOTEBOOK_TOKEN", ErrNotebookADC)
		return
	}
	if t.scopePinned && config.NotebookADCFileIdentity(raw) != t.storeScope {
		t.problem = fmt.Errorf("%w: the ADC file changed during this command; rerun to use its matching local database", ErrNotebookADC)
		return
	}
	// ADC may refresh again during a multi-page operation. Give its HTTP
	// requests a separate deadline from the first (possibly cancelled) page.
	authCtx := context.WithValue(context.WithoutCancel(ctx), oauth2.HTTPClient, &http.Client{Timeout: 20 * time.Second})
	t.credentials, t.problem = google.CredentialsFromJSON(authCtx, raw, notebookReadScope)
	if t.problem != nil {
		t.problem = fmt.Errorf("%w: review the local ADC file or repeat gcloud auth application-default login", ErrNotebookADC)
		return
	}
	var metadata struct {
		QuotaProjectID string `json:"quota_project_id"`
	}
	if len(t.credentials.JSON) > 0 {
		if err := json.Unmarshal(t.credentials.JSON, &metadata); err != nil {
			t.problem = fmt.Errorf("%w: could not read the quota project from the ADC file", ErrNotebookADC)
			return
		}
	}
	t.quotaProject = strings.TrimSpace(metadata.QuotaProjectID)
}

func (t *notebookTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Context().Value(notebookUploadSessionKey{}) != nil {
		return t.next.RoundTrip(req)
	}
	isGoogle := config.IsGoogleNotebookOrigin(req.URL)
	if !isGoogle && !(req.URL.Hostname() == "127.0.0.1" || req.URL.Hostname() == "localhost" || req.URL.Hostname() == "::1") {
		return t.next.RoundTrip(req)
	}
	req = req.Clone(req.Context())
	if t.project != "" {
		req.Header.Set(projectHeader, t.project)
	}
	if !isGoogle || !t.allowADC || req.Header.Get("Authorization") != "" {
		return t.next.RoundTrip(req)
	}
	t.credentialOnce.Do(func() { t.loadADC(req.Context()) })
	if t.problem != nil {
		return nil, t.problem
	}
	if req.Header.Get(projectHeader) == "" {
		if t.quotaProject == "" {
			return nil, fmt.Errorf("%w: set GEMINI_NOTEBOOK_QUOTA_PROJECT to the Google Cloud project with notebook.googleapis.com enabled", ErrNotebookADC)
		}
		req.Header.Set(projectHeader, t.quotaProject)
	}
	token, err := t.credentials.TokenSource.Token()
	if err != nil || !token.Valid() {
		return nil, fmt.Errorf("%w: refresh failed; repeat gcloud auth application-default login with the Notebook scope", ErrNotebookADC)
	}
	token.SetAuthHeader(req)
	return t.next.RoundTrip(req)
}
