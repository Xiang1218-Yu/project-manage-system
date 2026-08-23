package service

import "testing"

func TestMissingDefaultBranchDoesNotCrashCoverResolution(t *testing.T) {
	syncer := &SyncService{}
	got := syncer.resolveImageURL(
		"https://github.com/example/project",
		"assets/cover.png",
		remoteRepo{},
	)
	want := "https://raw.githubusercontent.com/example/project/main/assets/cover.png"
	if got != want {
		t.Fatalf("cover URL used wrong fallback branch: got=%q want=%q", got, want)
	}
}
