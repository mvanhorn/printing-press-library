// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"testing"
)

type paginatedGetClient struct {
	responses []string
	requests  []map[string]string
}

func (c *paginatedGetClient) GetWithHeaders(_ string, params map[string]string, _ map[string]string) (json.RawMessage, error) {
	index := len(c.requests)
	c.requests = append(c.requests, maps.Clone(params))
	if index >= len(c.responses) {
		return nil, fmt.Errorf("unexpected page request %d", index+1)
	}
	return json.RawMessage(c.responses[index]), nil
}

func TestPaginatedGet(t *testing.T) {
	const firstPage = `{"transactions":[{"id":"a"},{"id":"b"}],"page":{"nextPage":"b"}}`
	const lastPage = `{"transactions":[{"id":"c"}],"page":{}}`
	const rawPage = `{"transactions": [{"id":"a"}], "page":{"nextPage":"a"}}`

	tests := []struct {
		name           string
		responses      []string
		wantRequests   []map[string]string
		wantBody       string
		fetchAll       bool
		cursorParam    string
		nextCursorPath string
		hasMoreField   string
	}{
		{
			name:         "transactions across two pages",
			responses:    []string{firstPage, lastPage},
			wantRequests: []map[string]string{{"start_at": "a", "limit": "2"}, {"start_after": "b", "limit": "2"}},
			wantBody:     `[{"id":"a"},{"id":"b"},{"id":"c"}]`,
			fetchAll:     true,
			cursorParam:  "offset",
		},
		{
			name: "offset advances from a nonzero start until a short page",
			responses: []string{
				`{"total":2,"transactions":[1,2]}`,
				`{"total":2,"transactions":[3,4]}`,
				`{"total":1,"transactions":[5]}`,
			},
			wantRequests: []map[string]string{
				{"offset": "5", "limit": "2"},
				{"offset": "7", "limit": "2"},
				{"offset": "9", "limit": "2"},
			},
			wantBody:    "[1,2,3,4,5]",
			fetchAll:    true,
			cursorParam: "offset",
		},
		{
			name: "offset without a limit stops on an empty page",
			responses: []string{
				`{"total":2,"transactions":[1,2]}`,
				`{"total":1,"transactions":[3]}`,
				`{"total":0,"transactions":[]}`,
			},
			wantRequests: []map[string]string{nil, {"offset": "2"}, {"offset": "3"}},
			wantBody:     "[1,2,3]",
			fetchAll:     true,
			cursorParam:  "offset",
		},
		{
			name:         "offset requires a numeric total",
			responses:    []string{`{"total":"1","transactions":[1]}`},
			wantRequests: []map[string]string{nil},
			wantBody:     "[1]",
			fetchAll:     true,
			cursorParam:  "offset",
		},
		{
			name:         "numeric cursor keeps exact digits",
			responses:    []string{`{"cursor":9007199254740993,"transactions":[1]}`, `{"transactions":[2]}`},
			wantRequests: []map[string]string{nil, {"cursor": "9007199254740993"}},
			wantBody:     "[1,2]",
			fetchAll:     true,
			cursorParam:  "cursor",
		},
		{
			name:         "null cursor stops after one page",
			responses:    []string{`{"cursor":null,"transactions":[1]}`},
			wantRequests: []map[string]string{{"cursor": "123"}},
			wantBody:     "[1]",
			fetchAll:     true,
			cursorParam:  "cursor",
		},
		{
			name:         "repeated string cursor stops after the current page",
			responses:    []string{`{"after":"second","transactions":[1]}`, `{"after":"first","transactions":[2]}`},
			wantRequests: []map[string]string{{"after": "first"}, {"after": "second"}},
			wantBody:     "[1,2]",
			fetchAll:     true,
			cursorParam:  "after",
		},
		{
			name:         "stuck Mercury cursor",
			responses:    []string{firstPage, `{"transactions":[],"page":{"nextPage":"b"}}`},
			wantRequests: []map[string]string{nil, {"start_after": "b"}},
			wantBody:     `[{"id":"a"},{"id":"b"}]`,
			fetchAll:     true,
		},
		{
			name: "Mercury cursor cycle",
			responses: []string{
				`{"transactions":[1],"page":{"nextPage":"A"}}`,
				`{"transactions":[2],"page":{"nextPage":"B"}}`,
				`{"transactions":[3],"page":{"nextPage":"A"}}`,
			},
			wantRequests: []map[string]string{nil, {"start_after": "A"}, {"start_after": "B"}},
			wantBody:     `[1,2,3]`,
			fetchAll:     true,
		},
		{
			name:         "backward pagination stops after one page",
			responses:    []string{firstPage},
			wantRequests: []map[string]string{{"end_before": "c"}},
			wantBody:     `[{"id":"a"},{"id":"b"}]`,
			fetchAll:     true,
		},
		{
			name:           "known data key and configured pagination",
			responses:      []string{`{"data":[1],"other":[9],"next":"token","page":{"nextPage":"ignored"}}`, `{"data":[2],"more":true}`, `{"data":[3],"more":false}`},
			wantRequests:   []map[string]string{nil, {"cursor": "token"}, {"cursor": "token"}},
			wantBody:       `[1,2,3]`,
			fetchAll:       true,
			cursorParam:    "cursor",
			nextCursorPath: "next",
			hasMoreField:   "more",
		},
		{
			name:         "empty array makes fallback ambiguous",
			responses:    []string{`{"accounts":[1],"other":[],"page":{}}`},
			wantRequests: []map[string]string{nil},
			wantBody:     `[]`,
			fetchAll:     true,
		},
		{
			name:         "null is not an array",
			responses:    []string{`{"data":null,"accounts":[1],"other":null}`},
			wantRequests: []map[string]string{nil},
			wantBody:     `[1]`,
			fetchAll:     true,
		},
		{
			name:         "single page keeps raw response",
			responses:    []string{rawPage},
			wantRequests: []map[string]string{nil},
			wantBody:     rawPage,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &paginatedGetClient{responses: tt.responses}
			got, err := paginatedGet(client, "/transactions", tt.wantRequests[0], nil, tt.fetchAll, tt.cursorParam, tt.nextCursorPath, tt.hasMoreField)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.wantBody {
				t.Errorf("body = %s, want %s", got, tt.wantBody)
			}
			if len(client.requests) != len(tt.wantRequests) {
				t.Fatalf("requests = %v, want %v", client.requests, tt.wantRequests)
			}
			for i, want := range tt.wantRequests {
				if !maps.Equal(client.requests[i], want) {
					t.Errorf("request %d params = %v, want %v", i+1, client.requests[i], want)
				}
			}
		})
	}
}
