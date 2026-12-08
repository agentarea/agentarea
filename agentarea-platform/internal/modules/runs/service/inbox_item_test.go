package service

import "testing"

func TestAnInboxItemNamesWhoGaveTheTask(t *testing.T) {
	item := inboxItem(Task{ID: "t1", AgentID: "a1", Status: "blocked", CreatedBy: "u1"}, "Agent", nil, nil, nil)
	for _, f := range item {
		if f.Key == "created_by" {
			if f.Value != "u1" {
				t.Fatalf("created_by = %v, want u1", f.Value)
			}
			return
		}
	}
	t.Fatal("inbox item has no created_by")
}
