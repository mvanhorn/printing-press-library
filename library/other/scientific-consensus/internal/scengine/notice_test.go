package scengine

import "testing"

func TestDetectNotice(t *testing.T) {
	tests := []struct {
		title string
		want  Notice
	}{
		{"Vitamin D Reduces Falls and Hip Fractures in Vascular Parkinsonism but Not in Parkinson’s Disease [Retraction]", NoticeEditorial},
		{"Vitamin D Reduces Falls and Hip Fractures in Vascular Parkinsonism but Not in Parkinson’s Disease [Expression of Concern]", NoticeEditorial},
		{"Retraction Note: Vitamin D reduces fractures", NoticeEditorial},
		{"RETRACTION: Vitamin D reduces fractures", NoticeEditorial},
		{"Statement of Retraction: Vitamin D reduces fractures", NoticeEditorial},
		{"Expression of Concern.", NoticeEditorial},
		{"Editorial expression of concern.", NoticeEditorial},
		{"Author Correction: Vitamin D reduces fractures", NoticeEditorial},
		{"Correction to: Vitamin D reduces fractures", NoticeEditorial},
		{"[Correction: Vitamin D reduces fractures].", NoticeEditorial},
		{"Corrigendum: Vitamin D reduces fractures", NoticeEditorial},
		{"Erratum\n to: Vitamin D reduces fractures", NoticeEditorial},
		{"Expression\u00a0of Concern: Vitamin D reduces fractures", NoticeEditorial},

		{"A reader and author respond to \"Does calcium supplementation reduce fractures in older adults?\".", NoticeReply},
		{"Vitamin D and Incident Fractures. Reply.", NoticeReply},
		{"Vitamin D3 Supplementation and Bone Health-Reply.", NoticeReply},
		{"Vitamin D and fractures - Authors' reply.", NoticeReply},
		{"IBD and sleep: the authors’ reply", NoticeReply},
		{"Reply: Vitamin D and fractures", NoticeReply},
		{"Reply to: Vitamin D and fractures", NoticeReply},
		{"Authors' reply: Vitamin D and fractures", NoticeReply},
		{"Response to: Vitamin D and fractures", NoticeReply},
		{"Reply on \"Vitamin D and coronary atherosclerosis\".", NoticeReply},
		{"Letter in response to: 'Vitamin D and fractures' by Owen et al.", NoticeReply},
		{"Letter to the editor concerning the article: Vitamin D and fractures", NoticeReply},
		{"Response to Discussion: 'Vitamin D and fractures'.", NoticeReply},
		{"Comments on \"Vitamin D and fractures\".", NoticeReply},

		// Studies that use the same words.
		{"Vitamin D reduces fractures", NotNotice},
		{"", NotNotice},
		{"Correction of vitamin D deficiency reduces fractures", NotNotice},
		{"Surgical correction: outcomes in 40 patients", NotNotice},
		{"Lip retraction and tooth movement", NotNotice},
		{"Vitamin D and fractures (after correction for age)", NotNotice},
		{"Vitamin D deficiency (correction) and fracture risk", NotNotice},
		{"RETRACTED: Vitamin D reduces fractures", NotNotice},
		{"Bone microstructure in response to vitamin D", NotNotice},
		{"Response to vitamin D: a randomized trial", NotNotice},
		{"RESPONSE: a phase 3 trial of ruxolitinib", NotNotice},
		{"How do patients respond to \"sunshine\" advice?", NotNotice},
		{"Depression screening from text message reply", NotNotice},
		{"Comments on gestational diabetes mellitus", NotNotice},
		{"Letter to the Editor: Vitamin D in 200 patients", NotNotice},
	}
	for _, tt := range tests {
		if got := DetectNotice(tt.title); got != tt.want {
			t.Errorf("DetectNotice(%q) = %q, want %q", tt.title, got, tt.want)
		}
	}
}

func TestNoticeLabel(t *testing.T) {
	if got := NotNotice.Label(); got != "" {
		t.Errorf("NotNotice.Label() = %q, want empty", got)
	}
	if a, b := NoticeEditorial.Label(), NoticeReply.Label(); a == "" || b == "" || a == b {
		t.Errorf("labels must be set and differ: %q, %q", a, b)
	}
}
