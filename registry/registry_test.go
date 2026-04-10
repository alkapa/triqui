package registry

import "testing"

func TestFindReturnsKnownCLI(t *testing.T) {
	cli, ok := Find("claude")
	if !ok {
		t.Fatal("expected to find claude")
	}
	if cli.Name != "claude" {
		t.Fatalf("expected name claude, got %s", cli.Name)
	}
	if len(cli.Models) != 5 {
		t.Fatalf("expected 5 models, got %d", len(cli.Models))
	}
}

func TestFindReturnsNotFoundForUnknown(t *testing.T) {
	_, ok := Find("unknown-cli")
	if ok {
		t.Fatal("expected not found for unknown CLI")
	}
}

func TestAllReturnsAllCLIs(t *testing.T) {
	all := All()
	if len(all) < 3 {
		t.Fatalf("expected at least 3 CLIs, got %d", len(all))
	}
}

func TestNamesReturnsAllNames(t *testing.T) {
	names := Names()
	if len(names) < 3 {
		t.Fatalf("expected at least 3 names, got %d", len(names))
	}
	found := false
	for _, n := range names {
		if n == "claude" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected claude in names")
	}
}
