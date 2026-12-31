// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package rss

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/podcast-goat/internal/transcript"
)

func TestParseVTT(t *testing.T) {
	seg := func(ts int, text string) transcript.Segment {
		return transcript.Segment{TsSec: ts, Speaker: "Speaker", Text: text}
	}
	tests := []struct {
		name string
		body string
		want []transcript.Segment
	}{
		{
			name: "timings with hours",
			body: "WEBVTT\n\n00:00:01.000 --> 00:00:03.000\nHello there.\n\n01:02:03.000 --> 01:02:05.000\nSecond cue.\n",
			want: []transcript.Segment{seg(1, "Hello there."), seg(3723, "Second cue.")},
		},
		{
			name: "timings without hours",
			body: "WEBVTT\n\n00:01.000 --> 00:03.000\nHello there.\n\n59:58.000 --> 01:00:01.000\nSecond cue.\n\n01:00:01.000 --> 01:00:02.000\nThird cue.\n",
			want: []transcript.Segment{seg(1, "Hello there."), seg(3598, "Second cue."), seg(3601, "Third cue.")},
		},
		{
			name: "cue identifiers",
			body: "WEBVTT\n\n1\n00:00:01.000 --> 00:00:03.000\nHello there.\n\nintro-2\n00:00:03.000 --> 00:00:05.000\nSecond cue.\n",
			want: []transcript.Segment{seg(1, "Hello there."), seg(3, "Second cue.")},
		},
		{
			name: "no blank line between cues",
			body: "WEBVTT\n\n00:00:01.000 --> 00:00:03.000\nHello there.\n00:00:03.000 --> 00:00:05.000\nSecond cue.\n",
			want: []transcript.Segment{seg(1, "Hello there."), seg(3, "Second cue.")},
		},
		{
			name: "numbers that are speech",
			body: "WEBVTT\n\n1\n00:00:01.000 --> 00:00:03.000\nThe answer is\n42\n\n2\n00:00:03.000 --> 00:00:05.000\n1999\n",
			want: []transcript.Segment{seg(1, "The answer is 42"), seg(3, "1999")},
		},
	}
	for _, tt := range tests {
		for _, eol := range []string{"\n", "\r\n"} {
			got := parseVTT(strings.ReplaceAll(tt.body, "\n", eol))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("%s (line ending %q):\n got %+v\nwant %+v", tt.name, eol, got, tt.want)
			}
		}
	}
}
