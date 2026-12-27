package workbench

import (
	"al.essio.dev/pkg/shellescape"
	"github.com/google/uuid"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestCLIChannelCommandFitsWindows(t *testing.T) {
	// Include the login shell and SSH arguments used by Windows hosts running
	// a Linux guest. The fixture also allows for long, quoted project paths.
	workspace := "/projects/" + strings.Repeat("测试 project with ' quotes/", 64)
	body := cliChannelCommand("launch", `{"id":"`+uuid.NewString()+`","prefix":["claude"],"browser_assist":true,"worktree":"long-name","worktree_base":"`+workspace+`","workspace":"`+workspace+`.claude/worktrees/long-name"}`) + "; exec bash -i"
	script := "cd " + shellescape.Quote(workspace) + " && exec env TERM=xterm-256color COLORTERM=truecolor CAGE_WORKBENCH=1 bash -lic " + shellescape.Quote(body)
	server := &Server{profile: t.TempDir()}
	cmd := server.sshCommand(t.Context(), "-tt", server.sshTarget(), "--", script)
	units := 0
	for _, arg := range cmd.Args {
		// Conservatively count enclosing quotes, the separator or NUL, and
		// escaping every backslash and quote, so the check also runs on Unix.
		units += len(utf16.Encode([]rune(arg))) + strings.Count(arg, "\\") + strings.Count(arg, "\"") + 3
	}
	const createProcessLimit = 32767
	t.Logf("Windows SSH command upper bound: %d UTF-16 units", units)
	if units > createProcessLimit {
		t.Fatalf("channel command uses up to %d UTF-16 units (limit %d)", units, createProcessLimit)
	}
}
