package main

import "testing"

func TestTeamIdentityHonorsIsolation(t *testing.T) {
	t.Setenv("ISOLATED_CIRCUIT", "true")
	t.Setenv("PATH", "")
	for _, verb := range []string{"identity", "history", "pull", "push"} {
		args := []string{verb}
		if verb == "push" {
			args = append(args, "--revision", "1")
		}
		if code := runTeam(args); code != 1 {
			t.Errorf("team %s in isolation returned %d", verb, code)
		}
	}
}

func TestTeamRejectsIrrelevantFlags(t *testing.T) {
	t.Setenv("ISOLATED_CIRCUIT", "true")
	t.Setenv("PATH", "")
	for _, args := range [][]string{
		{"identity", "--revision", "0"},
		{"history", "--replace", "abc"},
		{"pull", "--revision", "2"},
		{"push", "--revision", "2", "--replace", "abc"},
	} {
		if code := runTeam(args); code != 2 {
			t.Errorf("team %v accepted unrelated flags, exit %d", args, code)
		}
	}
}
