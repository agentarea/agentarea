package domain

import (
	"strings"
	"testing"
)

func TestTheModelWindowLeadsWithTheLatestSystemPrompt(t *testing.T) {
	window := ModelWindow([]Entry{
		{Seq: 0, Kind: KindMessage, Role: "system", Content: "morning prompt"},
		{Seq: 1, Kind: KindMessage, Role: "user", Content: "hi"},
		{Seq: 2, Kind: KindMessage, Role: "assistant", Content: "hello"},
		{Seq: 3, Kind: KindMessage, Role: "system", Content: "redeployed prompt"},
		{Seq: 4, Kind: KindMessage, Role: "user", Content: "again"},
	})
	var got []string
	for _, e := range window {
		got = append(got, e.Content)
	}
	if len(got) != 4 || got[0] != "redeployed prompt" || got[1] != "hi" || got[3] != "again" {
		t.Fatalf("window = %q", got)
	}
}

func compactedRun() []Entry {
	skill := `<skill_content name="channel">Voice: ru-RU-DmitryNeural, rate +5%.</skill_content>`
	return []Entry{
		{Seq: 0, Kind: KindMessage, Role: "system", Content: "prompt"},
		{Seq: 1, Kind: KindMessage, Role: "user", Content: "Make episode 1, write it to outputs/ep1.mp4"},
		{Seq: 5, Kind: KindCompaction, Role: "user", Content: CompactionSummaryHeader + "\nWorked on the script.",
			Meta: map[string]any{"skills": []any{skill}}},
		{Seq: 6, Kind: KindMessage, Role: "assistant", Content: "Next, the voice."},
	}
}

func TestACompactedWindowKeepsTheFirstMessageAndTheActiveSkillsWordForWord(t *testing.T) {
	window := ModelWindow(compactedRun())
	var got []string
	for _, m := range window {
		got = append(got, m.AsMessage().Content)
	}
	if len(got) != 4 || got[1] != "Make episode 1, write it to outputs/ep1.mp4" {
		t.Fatalf("window = %q, want the first user message right after the system prompt", got)
	}
	if !strings.Contains(got[2], "Worked on the script.") || !strings.Contains(got[2], "ru-RU-DmitryNeural, rate +5%") {
		t.Fatalf("compaction reads %q, want the summary and the skill it keeps", got[2])
	}
}

func TestACompactionNeitherSummarizesNorReplacesThePinnedFirstMessage(t *testing.T) {
	summarize, skills, replaced := CompactionInput(ModelWindow(compactedRun()))
	for _, m := range summarize {
		if strings.Contains(m.Content, "outputs/ep1.mp4") {
			t.Fatalf("the pinned first message went into the summary: %+v", summarize)
		}
	}
	if len(replaced) != 1 || replaced[0].Seq != 6 {
		t.Fatalf("replaced = %+v, want only the message after the last compaction", replaced)
	}
	if len(skills) != 1 {
		t.Fatalf("skills = %q, want the carried skill once", skills)
	}
}

func TestAFirstMessageTooLargeToPinIsSummarizedLikeTheRest(t *testing.T) {
	run := compactedRun()
	run[1].Content = strings.Repeat("spec ", PinnedFirstMessageMaxTokens) // past the pin limit
	window := ModelWindow(run)
	for _, e := range window {
		if e.Seq == 1 {
			t.Fatal("a first message past the pin limit stayed in the window after the compaction")
		}
	}
	summarize, _, replaced := CompactionInput([]Entry{run[0], run[1], run[3]})
	if len(replaced) != 2 || !strings.Contains(summarize[0].Content, "spec spec") {
		t.Fatalf("replaced = %d, want the oversized first message summarized and replaced", len(replaced))
	}
}
