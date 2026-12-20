package workbench

import "testing"

func TestTerminalBatchPreservesOrder(t *testing.T) {
	q := make(chan []byte, 3)
	q <- []byte("b")
	q <- []byte("c")
	close(q)
	if got := string(terminalBatch([]byte("a"), q)); got != "abc" {
		t.Fatal(got)
	}
	if got := string(terminalBatch([]byte("x"), make(chan []byte))); got != "x" {
		t.Fatal(got)
	}
}

func TestLinuxWorkspaceAliases(t *testing.T) {
	root := "//wsl.localhost/Ubuntu/home/user"
	if !cliWorkspaceWithin("/wsl.localhost/Ubuntu/home/user/p", root, false) || cliWorkspaceWithin(root+"/../another", root, false) || cliWorkspaceWithin(root+"2", root, false) {
		t.Error("guest path matching")
	}
	if cliWorkspaceWithin("/wsl.localhost/Ubuntu/home/user", root, true) || !cliWorkspaceWithin(root, root, true) {
		t.Error("Windows UNC semantics")
	}
}
