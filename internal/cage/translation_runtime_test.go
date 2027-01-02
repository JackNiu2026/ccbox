package cage

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestTranslationRuntime(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("requires Python")
	}
	// Exercise the exact embedded payload without running prepare as root.
	script := strings.Replace(BrowserTranslationRuntime(), "\nprepare({", "\nplugin = dict({", 1)
	script += `
current = Path('browser-agent.mjs').read_text(encoding="utf-8")
def check(source):
    result = adapt(source, plugin)
    assert result.count('if (req.url === "/claude-reply")') == 1
    assert result.count('inlineTranslation: true') == 1
    assert 'frameTree.frame.loaderId' in result
    assert 'tab.id === input.id' in result
    assert 'import("/run/ccbox-translation/browser-assist.mjs")' in result
    assert 'await import("./browser-assist.mjs")' in result
    assert "function inlineClaude(" in plugin["inline"]
    assert "export async function claudeReply(" in plugin["assist"]
    subprocess.run(["node", "--input-type=module", "--check"], input=result.encode(), check=True)
    return result
expected = check(current)
old = current.replace("      inlineTranslation: true,\n", "")
old = old[:old.index("        // Restored tabs")] + old[old.index('        await cdp("Page.setInterceptFileChooserDialog"'):]
check(old)
legacy = old[:old.index('      if (req.url === "/claude-reply")')] + old[old.index('      if (req.url === "/assist")'):]
check(legacy)
assert adapt("unknown", plugin) is None
assert adapt(current + current, plugin) is None
assert adapt(expected, plugin) == expected
`
	// Keep the large bundle off the Windows command line.
	cmd := exec.Command(python, "-IB", "-")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestBrowserRuntimeSync(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("requires Python")
	}
	data, err := os.ReadFile("browser-runtime-test.py")
	if err != nil {
		t.Fatal(err)
	}
	script := strings.Replace(BrowserTranslationRuntime(), "\nprepare({", "\nplugin = dict({", 1)
	cmd := exec.Command(python, "-IB", "-")
	cmd.Stdin = strings.NewReader(script + "\n" + string(data))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
