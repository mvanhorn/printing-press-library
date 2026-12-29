package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSavedProfileCannotGrantConsent(t *testing.T) {
	flags := &rootFlags{}
	cmd := newAgentChatsStartCmd(flags)
	cmd.Flags().BoolVar(&flags.yes, "yes", false, "")
	t.Cleanup(resetProfileAppliedFlags)
	if err := ApplyProfileToFlags(cmd, &Profile{Values: map[string]string{"yes": "true"}}); err != nil || explicitConsent(cmd, flags) {
		t.Fatalf("saved confirmation was accepted or profile failed: %v", err)
	}
}

func TestSensitiveCommandsRequireExplicitConsent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request", r.URL.Path) }))
	defer server.Close()
	transcriptReadFlags(t, server)
	for _, args := range []string{
		"import agent-chats --input -",
		"library create-generation --prompt hello --type image",
		"library create-generation --prompt hello --type sound-effect",
		"videos documents generate v --prompt hello",
		"playlists videos access p --link-scope public",
		"playlists videos update-playlist-access p --body-json {\"linkScope\":\"public\"}",
		"account update-video-defaults --body-json {\"automatedEditing\":{\"agent\":{\"enabled\":true}}}",
		"account request-workspace-membership",
		"workspace invite-members --emails user@example.invalid --role member",
		"account update-video-defaults --automated-editing-agent-enabled",
		"library decompose-image --source-id su_example",
		"videos voiceover regenerate-segment vid_one seg_one",
		"videos voiceover add-segment vid_one --text hello --language en",
		`videos voiceover add-segment vid_one --body-json {"text":"hello","language":"en"}`,
	} {
		_, err := executeTranscriptRead(RootCmd(), append(strings.Fields(args), "--agent")...)
		if err == nil || !strings.Contains(err.Error(), "explicit --yes") {
			t.Errorf("%s: %v", args, err)
		}
	}
}

func TestGenerationCreditByRequestType(t *testing.T) {
	var calls []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/account":
			calls = append(calls, "account")
			fmt.Fprint(w, `{"credits":{"balance":0}}`)
		case "POST /v1/library/generations":
			calls = append(calls, fmt.Sprint(decodeFixtureBody(t, r)["type"]))
			fmt.Fprint(w, `{"generation":{"id":"test"}}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
	}))
	defer s.Close()
	transcriptReadFlags(t, s)
	for _, kind := range []string{"sound-effect", "image", "video"} {
		body := fmt.Sprintf(`{"type":%q,"prompt":"hello"}`, kind)
		for _, input := range [][]string{{"--type", kind, "--prompt", "hello"}, {"--body-json", body}, {"--stdin"}} {
			calls = nil
			cmd := RootCmd()
			cmd.SetIn(strings.NewReader(body))
			_, err := executeTranscriptRead(cmd, append([]string{"library", "create-generation", "--yes"}, input...)...)
			if kind == "sound-effect" {
				if err != nil || strings.Join(calls, " ") != "sound-effect" {
					t.Errorf("%s: %v %v", input, calls, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "no agent credits") || strings.Join(calls, " ") != "account" {
				t.Errorf("%s %s: %v %v", kind, input, calls, err)
			}
		}
	}
}

func TestSegmentModesAndCreditReads(t *testing.T) {
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		if r.URL.Path == "/v1/account" {
			fmt.Fprint(w, `{"credits":{"balance":10}}`)
			return
		}
		body := decodeFixtureBody(t, r)
		if body["atMs"] != float64(50) || (body["sourceId"] != "src" && body["voiceId"] != "voice") {
			t.Error(body)
		}
		fmt.Fprint(w, `{"segment":{"id":"seg"}}`)
	}))
	defer server.Close()
	transcriptReadFlags(t, server)
	for _, args := range []string{"--text hello", "--source-id src --text hello --language en", "--text hello --language en --voice female --voice-id v", "--source-id src --at-ms -1", "--body-json {} --source-id src"} {
		if _, err := executeTranscriptRead(RootCmd(), strings.Fields("videos voiceover add-segment v --agent --yes "+args)...); err == nil {
			t.Error(args)
		}
	}
	for _, args := range []string{"--source-id src", "--text hello --language en --voice-id voice --yes"} {
		if _, err := executeTranscriptRead(RootCmd(), strings.Fields("videos voiceover add-segment v --agent --at-ms 50 "+args)...); err != nil {
			t.Error(err)
		}
	}
	if strings.Join(calls, " ") != "/v1/videos/v/voiceover/segments /v1/account /v1/videos/v/voiceover/segments /v1/account" {
		t.Error(calls)
	}
}

func TestSensitiveStdinAndEnabledAgentSettings(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/account/video-defaults" {
			t.Error("unexpected request", r.Method, r.URL.Path)
		}
		fmt.Fprint(w, `{"automatedEditing":{"agent":{"enabled":true}}}`)
	}))
	defer server.Close()
	transcriptReadFlags(t, server)
	for args, body := range map[string]string{
		"account update-video-defaults --automated-editing-agent-prompt Hello": "",
		"account update-video-defaults --stdin":                                `{"automatedEditing":{"agent":{"skills":["fixture"]}}}`,
		"playlists videos access p --stdin":                                    `{"linkScope":"public"}`,
		"videos documents generate v --stdin":                                  `{"prompt":"summary"}`,
		"library create-generation --stdin":                                    `{"prompt":"test","type":"image"}`,
		"videos voiceover add-segment v --stdin":                               `{"text":"test","language":"en"}`,
	} {
		cmd := RootCmd()
		cmd.SetIn(strings.NewReader(body))
		if _, err := executeTranscriptRead(cmd, append(strings.Fields(args), "--agent")...); err == nil || !strings.Contains(err.Error(), "explicit --yes") {
			t.Error(args, err)
		}
	}
}
