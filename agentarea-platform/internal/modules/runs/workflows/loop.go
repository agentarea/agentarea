package workflows

import (
	"crypto/sha256"
	"encoding/hex"

	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// versionLoopDetection nudges, then stops, a run whose turns keep coming out the same.
const versionLoopDetection = "loop-detection"

// A turn whose calls got the same results as the turn before it made no progress:
// loopNudgeAt such turns in a row earn the model a nudge, one more stops the run.
const loopNudgeAt = 3

const loopNudge = "Your last tool calls got the same result three times in a row. Repeating them will not change it: " +
	"change your approach, or finish with what you have and say what stopped you."

// Loop is how many turns in a row came out the same, by their calls and results.
type Loop struct {
	Signature string `json:"signature,omitempty"`
	Repeats   int    `json:"repeats,omitempty"`
	Nudged    bool   `json:"nudged,omitempty"`
}

// noteToolResults keeps the results of the running turn's calls as they are recorded.
func (r *agentRun) noteToolResults(messages []Message) {
	if r.turnResults == nil {
		return
	}
	for _, m := range messages {
		if m.Role == "tool" && m.ToolCallID != "" {
			r.turnResults[m.ToolCallID] = m.Content
		}
	}
}

// watchForLoop compares the turn that made calls with the turns before it.
// The signature is each call's tool and result, so a call whose result changes, a status
// checked until it is done, is progress, while the same answer to different arguments is not.
// A turn that waited, asked a person or finished starts over.
func (r *agentRun) watchForLoop(ctx workflow.Context, calls []ToolCall) error {
	r.noteToolResults(r.messages)
	results := r.turnResults
	r.turnResults = nil
	if workflow.GetVersion(ctx, versionLoopDetection, workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		return nil
	}
	for _, c := range calls {
		switch c.Name {
		case domain.ToolWait, domain.ToolRequestUserInput, domain.ToolCompletion, domain.ToolTaskComplete:
			r.loop = Loop{}
			return nil
		}
	}
	h := sha256.New()
	for _, c := range calls {
		h.Write([]byte(c.Name + "\x00" + results[c.ID] + "\x00"))
	}
	sig := hex.EncodeToString(h.Sum(nil))
	if sig != r.loop.Signature {
		r.loop = Loop{Signature: sig, Repeats: 1}
		return nil
	}
	r.loop.Repeats++
	switch {
	case r.loop.Nudged:
		return nonRetryable("The agent kept making calls that got the same result after it was told they would not change it.", ErrLoopDetected)
	case r.loop.Repeats >= loopNudgeAt:
		r.loop.Nudged = true
		r.messages = append(r.messages, platformNudge(loopNudge))
	}
	return nil
}
