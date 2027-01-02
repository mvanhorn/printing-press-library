// Copyright 2026 Felix Banuchi and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Peloton serves the class schedule only from its GraphQL gateway, a
// different host from the REST API the generated client targets. This client is
// deliberately separate: it sends the managed bearer token and nothing else, so
// the REST session cookie never reaches the second host.
const scheduleGatewayURL = "https://gql-graphql-gateway.prod.k8s.onepeloton.com/graphql"

const maxScheduleResponseBytes = 4 << 20

const scheduledClassSelection = `id scheduledStartTime scheduledEndTime pelotonClass { classId title }`

const scheduleListQuery = `query YourScheduleItems($startTime: DateTime!, $endTime: DateTime!) {
  userScheduledItemsList(startTime: $startTime, endTime: $endTime) {
    __typename
    ... on YourScheduleItemList {
      yourScheduleItems {
        __typename
        ... on ScheduledClass { ` + scheduledClassSelection + ` }
      }
    }
  }
}`

const scheduleAddMutation = `mutation AddClassToSchedule($id: ID!, $startTime: DateTime!) {
  addClassToSchedule(scheduledClassInput: {id: $id, scheduledStartTime: $startTime}) {
    __typename
    ... on ScheduledClass { ` + scheduledClassSelection + ` }
    ... on ScheduledClassDoesNotExistError { code message }
    ... on CannotScheduleClassError { code message }
  }
}`

const scheduleRemoveMutation = `mutation RemoveClassFromSchedule($id: String!) {
  removeClassFromSchedule(scheduledClassId: $id) {
    __typename
    ... on ScheduledClass { id }
    ... on ScheduledClassDoesNotExistError { code message }
    ... on CannotScheduleClassError { code message }
  }
}`

// scheduleGateway is the seam the commands use, replaceable in tests.
type scheduleGateway struct {
	url    string
	token  string
	client *http.Client
}

var newScheduleGateway = func(flags *rootFlags) (*scheduleGateway, error) {
	token, err := managedPelotonAccessToken()
	if err != nil {
		return nil, authErr(err)
	}
	timeout := 30 * time.Second
	if flags != nil && flags.timeout > 0 && flags.timeout < timeout {
		timeout = flags.timeout
	}
	return &scheduleGateway{url: scheduleGatewayURL, token: token, client: &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

type wireScheduledClass struct {
	Typename     string    `json:"__typename"`
	ID           string    `json:"id"`
	StartTime    time.Time `json:"scheduledStartTime"`
	EndTime      time.Time `json:"scheduledEndTime"`
	PelotonClass struct {
		ClassID string `json:"classId"`
		Title   string `json:"title"`
	} `json:"pelotonClass"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// scheduleRejection is Peloton's own typed refusal: the write did not happen.
type scheduleRejection struct{ typename, message string }

func (e *scheduleRejection) Error() string {
	return fmt.Sprintf("Peloton refused the schedule change: %s (%s)", e.message, e.typename)
}

// scheduleUnclear marks a request whose effect is unknown: a transport failure,
// a 5xx, or a reply that does not say what happened. A write that ends this way
// may have been applied, so callers must read the schedule before reporting.
type scheduleUnclear struct{ err error }

func (e *scheduleUnclear) Error() string { return e.err.Error() }
func (e *scheduleUnclear) Unwrap() error { return e.err }

// call sends one operation and returns the named root field of data.
func (g *scheduleGateway) call(ctx context.Context, kind, op, document, field string, variables map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]any{"operationName": op, "query": document, "variables": variables})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.url+"?"+url.Values{kind: {op}}.Encode(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("Peloton-Platform", "web")
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, &scheduleUnclear{apiErr(fmt.Errorf("Peloton schedule request %s failed: %w", op, err))}
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxScheduleResponseBytes))
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, authErr(fmt.Errorf("Peloton rejected the schedule request %s with HTTP %d", op, resp.StatusCode))
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, rateLimitErr(fmt.Errorf("Peloton rate-limited the schedule request %s", op))
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		return nil, apiErr(fmt.Errorf("Peloton rejected the schedule request %s with HTTP %d: %s", op, resp.StatusCode, truncate(string(raw), 300)))
	case resp.StatusCode != http.StatusOK:
		return nil, &scheduleUnclear{apiErr(fmt.Errorf("Peloton schedule request %s returned HTTP %d", op, resp.StatusCode))}
	case readErr != nil:
		return nil, &scheduleUnclear{apiErr(fmt.Errorf("reading Peloton schedule reply to %s: %w", op, readErr))}
	}
	var reply struct {
		Data   map[string]json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, &scheduleUnclear{apiErr(fmt.Errorf("decoding Peloton schedule reply to %s: %w", op, err))}
	}
	if len(reply.Errors) > 0 {
		return nil, &scheduleUnclear{apiErr(fmt.Errorf("Peloton schedule request %s returned an error: %s", op, truncate(reply.Errors[0].Message, 300)))}
	}
	value, ok := reply.Data[field]
	if !ok || string(value) == "null" {
		return nil, &scheduleUnclear{apiErr(fmt.Errorf("Peloton schedule reply to %s has no %s", op, field))}
	}
	return value, nil
}

func (g *scheduleGateway) list(ctx context.Context, from, to time.Time) ([]wireScheduledClass, error) {
	raw, err := g.call(ctx, "query", "YourScheduleItems", scheduleListQuery, "userScheduledItemsList", map[string]any{
		"startTime": gatewayTime(from), "endTime": gatewayTime(to),
	})
	if err != nil {
		return nil, err
	}
	var reply struct {
		Typename string                `json:"__typename"`
		Items    *[]wireScheduledClass `json:"yourScheduleItems"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, apiErr(fmt.Errorf("decoding the Peloton schedule: %w", err))
	}
	// Never report an unrecognized reply as an empty schedule.
	if reply.Items == nil {
		return nil, apiErr(fmt.Errorf("Peloton returned %q instead of a schedule list", reply.Typename))
	}
	for _, item := range *reply.Items {
		if item.Typename == "ScheduledClass" && (item.ID == "" || item.PelotonClass.ClassID == "" || item.StartTime.IsZero()) {
			return nil, apiErr(errors.New("Peloton returned a scheduled class without its id, class or start time"))
		}
	}
	return *reply.Items, nil
}

func (g *scheduleGateway) add(ctx context.Context, rideID string, start time.Time) (string, error) {
	return g.write(ctx, "AddClassToSchedule", scheduleAddMutation, "addClassToSchedule", map[string]any{
		"id": onDemandClassID(rideID), "startTime": gatewayTime(start),
	})
}

func (g *scheduleGateway) remove(ctx context.Context, scheduledID string) error {
	_, err := g.write(ctx, "RemoveClassFromSchedule", scheduleRemoveMutation, "removeClassFromSchedule", map[string]any{"id": scheduledID})
	return err
}

func (g *scheduleGateway) write(ctx context.Context, op, document, field string, variables map[string]any) (string, error) {
	raw, err := g.call(ctx, "mutation", op, document, field, variables)
	if err != nil {
		return "", err
	}
	var result wireScheduledClass
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", &scheduleUnclear{apiErr(fmt.Errorf("decoding Peloton's answer to %s: %w", op, err))}
	}
	switch {
	case result.Typename == "ScheduledClass" && result.ID != "":
		return result.ID, nil
	case strings.HasSuffix(result.Typename, "Error"):
		return "", apiErr(&scheduleRejection{result.Typename, result.Message})
	}
	return "", &scheduleUnclear{apiErr(fmt.Errorf("Peloton answered %s with unexpected type %q", op, result.Typename))}
}

// onDemandClassID wraps a plain ride id in the form the gateway's add mutation
// requires: base64 of a JSON object, spaced exactly as Peloton's web app sends.
func onDemandClassID(rideID string) string {
	return base64.StdEncoding.EncodeToString([]byte(
		`{"home_peloton_id": null, "ride_id": "` + rideID + `", "studio_peloton_id": null, "type": "on_demand"}`))
}

func gatewayTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
