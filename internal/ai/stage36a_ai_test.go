package ai

import (
	"strings"
	"testing"
)

func TestStage36A_C20_ProposalSystemPromptIncludesPresentationActions(t *testing.T) {
	if !strings.Contains(proposalSystemPrompt, "presentation.configure") || !strings.Contains(proposalSystemPrompt, "presentation.slide.add") {
		t.Fatalf("C-20 regression: proposalSystemPrompt missing presentation.configure / presentation.slide.add")
	}
}
