import { ScreenTranslation } from "./screen-translation";
import { terminalOutput } from "./terminal-output.mjs";
import { isMac, terminalModifier } from "./platform.mjs";
import React, {
  useEffect,
  useRef,
  useState,
  useImperativeHandle,
  forwardRef,
} from "react";
import { useAppearance } from "./appearance";
import { terminalTheme, systemCodeFont } from "./appearance-state.mjs";
import { Terminal } from "../.generated/xterm.mjs";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { claudeLoginLink, isClaudeLoginLink } from "./terminal-login-link.mjs";
import { FitAddon } from "@xterm/addon-fit";
import RFB from "../.generated/novnc/core/rfb.js";
import { api, writeClipboard, nativeAvailable, native } from "./api";
import { runtimeSocketURL, getClientContext } from "./client-context.mjs";
import { displayPaths } from "./client-view-state.mjs";
import { reportDiagnostic } from "./diagnostics.mjs";
import { followDisplay } from "./native-display.mjs";
import { readClipboardContent, transferFiles, hasFiles, imagePayload, prepareClipboardPaste, sendImage } from "./image-transfer";
import { terminalClipboardText } from "./terminal-clipboard.mjs";
import { sendFiles, shellFilePaths } from "./file-transfer";
import { installRemoteInput } from "./remote-input";
import { useWindowVisibility } from "./window-visibility";
import { displayGeometry, displaySizeSync, watchPixelRatio } from "./remote-display.mjs";
import { installLocalCursorFallback } from "./remote-cursor.mjs";
import { guestKeys } from "./guest-keys.mjs";
import { translate as tr } from "./message-catalog.mjs";
import { RefreshCw, Clipboard, ArrowUpRight } from "lucide-react";
import { SessionAccount } from "./session-account";
import "@xterm/xterm/css/xterm.css";

const terminalAccountRequest = (path, options) => api("/cli" + path, options.body);

export const RemoteView = forwardRef(function RemoteView(
  { visible, focused = true, keyboard, guestPlatform = "linux", systemClipboard = true, tabId, copyScope = tabId, translatePage = false, onStatus, onFallback, desktop = false, desktopInstance = "", clientSession, onConnected, desktopInline = false, zoom = 1 },
  ref,
) {
  const windowVisible = useWindowVisibility();
  const screenVisible = visible && windowVisible;
  const box = useRef(),
    rfb = useRef(),
    input = useRef(),
    current = useRef({ visible, keyboard, onStatus, onFallback }),
    displayResize = useRef();
  const pasteEpoch = useRef(0);
  React.useLayoutEffect(() => { pasteEpoch.current++; }, [copyScope, desktopInstance, clientSession, screenVisible, focused]);
  current.current = { visible: screenVisible && focused, keyboard, guestPlatform, systemClipboard, tabId, onStatus, onFallback, zoom };
  const failures = useRef(0);
  const [connection, setConnection] = useState("connecting"),
    [attempt, setAttempt] = useState(0),
    [sizeError, setSizeError] = useState(false);
  useEffect(() => { displayResize.current?.update(); }, [zoom]);
  useEffect(() => { input.current?.cancelCopy(); }, [copyScope]);
  useImperativeHandle(ref, () => ({
    focus: () => rfb.current?.focus(),
    edit: (action) =>
      input.current?.focused()
        ? input.current?.edit(action)
        : false,
    copy: () => input.current?.copy(),
    receiveCopy: (value) => input.current?.receiveCopy(value),
    paste: () => input.current?.readAndPaste(),
    pasteText: (text) => input.current?.paste(text),
    transfer: () =>
      onFallback(input.current?.text() || "", "可在此使用本机复制、粘贴。"),
  }));
  useEffect(() => {
    if (!screenVisible) return;
    const container = box.current;
    if (!container) return;
    let disposed = false,
      client,
      resizeObserver,
      unwatchDensity,
      sizeSync,
      keys,
      stopDisplay,
      reconnectTimer;
    setConnection("connecting");
    setSizeError(false);
    const retry = () => {
      if (disposed) return;
      onConnected?.(false);
      setConnection("disconnected");
      clearTimeout(reconnectTimer);
      reconnectTimer = setTimeout(
        () => setAttempt((v) => v + 1),
        Math.min(1000 * 2 ** failures.current++, 5000),
      );
    };
    const { prefix: desktopPrefix, input: inputPath } = displayPaths(desktop, desktopInstance, clientSession);
    const controller = clientSession ? new AbortController() : null;
    const request = controller ? (path, body) => api(path, body, undefined, {}, controller) : api;
    request(`${desktopPrefix}/vnc-credentials`)
      .then(({ password, display_scale, dynamic_scale, pixel_wheel }) => {
        if (disposed) return;
        // Such a guest renders at the density of the screen showing it.
        let followScreen = dynamic_scale === true;
        client = new RFB(
          container,
          runtimeSocketURL(`${desktopPrefix}/vnc`),
          {
            ccboxDirectDisplay: !desktop && guestPlatform === "linux" && window.ccboxDirectDisplay === true,
            ccboxLocalBrowser: !desktop && guestPlatform === "linux" && getClientContext().mode === "local",
            credentials: { password }, cageBrowserDisplay: !desktop, cageCursorFallback: desktop && guestPlatform === "windows",
            // The Linux browser scrolls its page by the distance of a trackpad
            // gesture. A menu or a second pane declines it and gets wheel steps.
            cageWheelSink: !desktop && pixel_wheel === true
              ? wheel => api("/browser/wheel", wheel).then(reply => reply?.handled === true)
              : undefined,
          },
        );
        // Older controllers may omit the distribution during reconnect.
        // Use the same platform classification as the keyboard path below.
        const fullscreenBrowser = !desktop && !/^(windows|darwin|macos)/.test(guestPlatform || "");
        const initialScale = display_scale === 1.5 ? 1.5 : 2;
        if (fullscreenBrowser) client._display.fullscreenScale = initialScale;
        rfb.current = client;
        client.addEventListener("ccboxdisplaybacklog", () => {
          if (!disposed) reportDiagnostic("frontend", "Local browser VNC decode backlog reached 2 MiB. Requested incremental updates.");
        });
        if (!/^(windows|darwin|macos)/.test(guestPlatform || "")) {
          // A Linux guest takes key events as sent; see guest-keys.mjs. The
          // other systems arrive here as "macos" and "windows-11".
          keys = guestKeys(client.sendKey.bind(client));
          client.sendKey = keys.sendKey;
        }
        installLocalCursorFallback(client._cursor,
          !desktop && ["darwin", "macos"].includes(guestPlatform));
        client.scaleViewport = true;
        client.resizeSession = false;
        client.background = "#ffffff";
        client.qualityLevel = 8;
        client.compressionLevel = 2;
        client.addEventListener("connect", () => {
          if (disposed) return;
          failures.current = 0;
          setConnection("connected");
          onConnected?.(true);
          if (!desktop && guestPlatform === "linux" && nativeAvailable()) {
            try {
              stopDisplay = followDisplay(client, container, getClientContext, native, () => current.current.visible && !disposed);
            } catch {
              // Optional native composition cannot interrupt VNC setup.
            }
          }
          sizeSync = displaySizeSync(
            async (size) => {
              const reply = await request(desktop ? desktopPrefix + "/resize" : "/browser/resize", size);
              if (fullscreenBrowser && !disposed) client._display.fullscreenScale = reply?.scale || initialScale;
              // The guest kept its own density: size the display for that one.
              if (size.scale !== undefined && reply?.scale !== size.scale && followScreen) {
                followScreen = false;
                resize();
              }
            },
            { onError: () => setSizeError(true), onSuccess: () => setSizeError(false) },
          );
          const resize = () => {
            if (disposed) return;
            sizeSync.update(displayGeometry(container.getBoundingClientRect(), {
              desktop, zoom: current.current.zoom, density: display_scale,
              pixelRatio: followScreen ? window.devicePixelRatio : undefined,
            }));
          };
          displayResize.current = { update: resize, retry: () => sizeSync.retry() };
          resizeObserver = new ResizeObserver(resize);
          resizeObserver.observe(container);
          unwatchDensity = watchPixelRatio(resize);
          resize();
          const preparePaste = () => {
            const epoch = pasteEpoch.current;
            const id = current.current.tabId;
            return prepareClipboardPaste(desktop ? "desktop" : "browser", id, {
              desktop: desktopInstance,
              valid: () => epoch === pasteEpoch.current && !disposed && current.current.visible && current.current.tabId === id,
            });
          };
          input.current = installRemoteInput({
            events: client,
            setKeyboardTarget: target => client.cageSetKeyboardTarget(target),
            sendKey: (...key) => client.sendKey(...key),
            focus: () => client.focus(),
            pasteText: text => {
              if (desktop || current.current.systemClipboard) return client.cagePasteText(text);
              const prepared = preparePaste();
              return client.cageRunInput(() => prepared.send({ text })).finally(() => prepared.dispose());
            },
            runKeyAction: action => client.cageRunInput(action),
          }, container, {
            guestPlatform: () => current.current.guestPlatform,
            systemClipboard: () => current.current.systemClipboard,
            copyText: !desktop
              ? (_sendCopy, valid, { id, context, key }) => {
                if (current.current.systemClipboard !== false) return undefined;
                if (!valid()) throw new Error("复制位置已切换，请重新复制");
                return api("/browser/" + (key === "x" ? "cut" : "copy"), { id, context });
              }
              : undefined,
            setCopyContext: desktop ? undefined : (context, valid) => client.cageRunInput(async () => {
              if (!valid()) return;
              try { await api("/browser/copy-context", { id: current.current.tabId, context }); }
              catch {
                if (valid()) {
                  input.current?.cancelCopy();
                  current.current.onStatus("复制按钮同步暂未就绪，可使用复制快捷键或文本传递");
                }
                // A metadata failure must not cancel the user's queued click.
              }
            }),
            preparePaste: clientSession ? undefined : preparePaste,
            pasteContent: (content, prepared) => {
              const id = current.current.tabId;
              const epoch = pasteEpoch.current;
              const valid = () => (prepared?.valid?.() ?? true) && epoch === pasteEpoch.current &&
                !disposed && current.current.visible && current.current.tabId === id;
              return client.cagePasteContent(content,
                (payload) => {
                  if (clientSession) throw new Error(tr("此窗口仅支持粘贴文本。"));
                  if (!valid()) throw new Error("输入目标已切换，请重新粘贴图片");
                  return payload.files || payload.fileSelection
                    ? sendFiles(payload, desktop ? "desktop" : "browser", id, { valid, desktop: desktopInstance })
                    : sendImage(payload, desktop ? "desktop" : "browser", id, { prepared });
                }, valid, !desktop && !current.current.systemClipboard ? text => prepared.send({ text }) : undefined);
            },
            insertText: (text) => {
              if (desktop) {
                if (clientSession || !window.cageSharedClipboardActive) return client.cagePasteText(text);
                return client.cageRunInput(async () => {
                  const valid = () => !disposed && current.current.visible;
                  const state = await api(inputPath, { target: "desktop", id: "desktop", mode: "status" });
                  if (!state.available || !valid()) throw new Error("输入位置已失去焦点，请重新点击输入框");
                  const session = crypto.randomUUID().replaceAll("-", "");
                  const begun = await api(inputPath, { target: "desktop", id: "desktop", mode: "begin", context: state.context, session, sequence: 0 });
                  if (!begun.available || !valid()) throw new Error("输入位置已失去焦点，请重新点击输入框");
                  const result = await api(inputPath, { target: "desktop", id: "desktop", mode: "commit", session, sequence: 1, text });
                  if (!result.available) throw new Error("文字输入未完成，请重新点击输入框");
                });
              }
              const id = current.current.tabId;
              return client.cageRunInput(() => {
                if (disposed || !current.current.visible || current.current.tabId !== id)
                  throw new Error("输入位置已切换，请重新输入");
                return api("/browser/insert-text", { id, text });
              });
            },
            insertComposition: (id, value) => clientSession && value.mode === "cancel"
              ? api(inputPath, {target:"desktop", id, ...value}, "POST", {}, {signal:AbortSignal.timeout(3000)})
              : client.cageRunInput(async () => {
              if (value.mode !== "cancel" && (disposed || !current.current.visible ||
                  (desktop ? "desktop" : current.current.tabId) !== id))
                throw new Error("输入位置已切换，请重新输入");
              const body = { target: desktop ? "desktop" : "browser", id, ...value };
              const result = await request(inputPath, body);
              if (value.mode !== "cancel" && !result.available)
                throw new Error("输入位置已失去焦点，请重新输入");
              return result;
            }),
            tabId: () => desktop ? "desktop" : current.current.tabId,
            caretRect: async (session) => {
              const id = desktop ? "desktop" : current.current.tabId;
              const value = await request(inputPath, { target: desktop ? "desktop" : "browser", id, mode: "status", session });
              return !disposed && current.current.visible &&
                (desktop ? "desktop" : current.current.tabId) === id ? value : null;
            },
            mode: () => current.current.keyboard,
            isActive: () => current.current.visible,
            onStatus: (t) => current.current.onStatus(t),
            onFallback: (...args) => current.current.onFallback(...args),
          });
          if (current.current.visible && !document.activeElement?.closest(".chrome, .inline-tools, .translation-notice")) client.focus();
        });
        client.addEventListener("disconnect", () => {
          stopDisplay?.();
          keys?.stop();
          if (disposed) return;
          input.current?.dispose();
          input.current = null;
          sizeSync?.dispose();
          resizeObserver?.disconnect();
          unwatchDensity?.();
          displayResize.current = null;
          retry();
        });
        client.addEventListener("securityfailure", () => {
          retry();
        });
      })
      .catch(() => {
        retry();
      });
    return () => {
      disposed = true;
      controller?.abort();
      onConnected?.(false);
      stopDisplay?.();
      sizeSync?.dispose();
      displayResize.current = null;
      clearTimeout(reconnectTimer);
      resizeObserver?.disconnect();
      unwatchDensity?.();
      input.current?.dispose();
      input.current = null;
      keys?.stop();
      client?.disconnect();
      rfb.current = null;
    };
  }, [attempt, screenVisible, desktop, desktopInstance, clientSession, onConnected, guestPlatform]);
  useEffect(() => {
    if (focused && screenVisible && connection === "connected") {
      const t = setTimeout(() => { if (!document.activeElement?.closest(".chrome, .inline-tools, .translation-notice")) rfb.current?.focus(); }, 80);
      return () => clearTimeout(t);
    }
  }, [focused, screenVisible, connection]);
  const translate = !clientSession && connection === "connected" && screenVisible && focused && (desktop || translatePage);
  return (
    <div className={`remote-view ${visible ? "" : "concealed"}`}>
      <div className="remote-canvas" ref={box} />
      {translate && <ScreenTranslation instance={desktop ? desktopInstance : ""} desktopInline={desktop && desktopInline} tab={desktop ? null : translatePage} />}
      {sizeError && connection === "connected" && (
        <div className="remote-size-warning connection-banner" role="alert">
          {tr("画面尺寸未能同步，显示比例可能不准确。")}
          <button onClick={() => displayResize.current?.retry()}>{tr("重试调整")}</button>
        </div>
      )}
      {connection !== "connected" && (
        <div className="view-overlay">
          <RefreshCw className={connection === "connecting" ? "spin" : ""} />
          <h3>
            {tr(connection === "connecting" ? "正在连接画面" : "画面连接已断开")}
          </h3>
          <p>{tr("后台任务不会因画面断开而自动结束。")}</p>
          {connection === "disconnected" && (
            <button
              className="primary"
              onClick={() => setAttempt((v) => v + 1)}
            >
              {tr("重新连接画面")}
            </button>
          )}
        </div>
      )}
    </div>
  );
});

export function TerminalView({ session, visible, focused = true, onStatus, onControls, onAccountChanged, onLoginTab }) {
  const { appearance, theme, variant } = useAppearance();
  const box = useRef(),
    instance = useRef(),
    fit = useRef(),
    socket = useRef();
  const [connected, setConnected] = useState(false),
    [attempt, setAttempt] = useState(0),
    [preparing, setPreparing] = useState(Boolean(session.cli_session_id && !session.closed));
  const revealStartup = useRef();
  const reconnect = useRef({ id: session.id, failures: 0 });
  const closedRef = useRef(session.closed);
  closedRef.current = session.closed;
  const focusInput = () => {
    if (visibleRef.current && !closedRef.current && !box.current?.classList.contains("terminal-preparing"))
      instance.current?.focus();
  };
  const visibleRef = useRef(visible);
  visibleRef.current = visible;
  const focusedRef = useRef(focused);
  focusedRef.current = focused;
  useEffect(() => {
    if (reconnect.current.id !== session.id) reconnect.current = { id: session.id, failures: 0 };
    let retryTimer, stableTimer;
    let disposed = false, emittingPaste = false, inputChain = Promise.resolve();
    const enqueue = (action) => {
      const result = inputChain.then(action);
      inputChain = result;
      const reset = () => { if (inputChain === result) inputChain = Promise.resolve(); };
      result.then(reset, reset);
      return result;
    };
    const activateLogin = async (_event, uri) => {
      if (disposed || !visibleRef.current || !focusedRef.current || !isClaudeLoginLink(uri)) return;
      try {
        const tab = await api(`/terminals/${session.id}/login-link`, { url: uri });
        if (!disposed && visibleRef.current && focusedRef.current) onLoginTab?.(tab);
      } catch (error) { if (!disposed) onStatus(error.message); }
    };
    const terminal = new Terminal({
      linkHandler: { activate(event, uri) {
        if (isClaudeLoginLink(uri)) return void activateLogin(event, uri);
        // Keep xterm's user confirmation for other explicit HTTP(S) links.
        if (window.confirm(`打开此终端链接？\n${uri}`)) window.open(uri, "_blank", "noopener,noreferrer");
      } },
      fontFamily: theme.fonts.code || systemCodeFont,
      fontSize: appearance.codeFontSize,
      lineHeight: 1.3,
      cursorBlink: true,
      macOptionClickForcesSelection: true,
      minimumContrastRatio: 4.5,
      scrollback: 6000,
      theme: terminalTheme(theme, variant),
    });
    const fitter = new FitAddon();
    terminal.loadAddon(fitter);
    terminal.loadAddon(new WebLinksAddon(activateLogin, { urlRegex: claudeLoginLink }));
    terminal.open(box.current);
    instance.current = terminal;
    fit.current = fitter;
    const ws = new WebSocket(
      runtimeSocketURL(`/terminals/${session.id}/stream`),
    );
    ws.binaryType = "arraybuffer";
    socket.current = ws;
    let startupPending = Boolean(session.cli_session_id && !session.closed);
    let startupVisible = !startupPending;
    setPreparing(startupPending);
    const reveal = () => {
      if (disposed || startupVisible) return;
      startupVisible = true;
      clearTimeout(startupTimer);
      setPreparing(false);
    };
    revealStartup.current = reveal;
    // A stalled launch or login prompt must remain accessible. The output is
    // retained in xterm throughout preparation, including on reconnect.
    const startupTimer = startupPending ? setTimeout(reveal, 8000) : null;
    const painted = () => {
      if (disposed || startupPending || startupVisible) return;
      const buffer = terminal.buffer.active;
      const screen = Array.from({ length: terminal.rows }, (_, row) =>
        buffer.getLine(buffer.viewportY + row)?.translateToString(true) || "",
      ).join("").replace(/\s/g, "");
      // Channel registration can precede the TUI's final repaint. Reveal only
      // after the confirmation has left the visible screen.
      if (!screen.includes("WARNING:Loadingdevelopmentchannels")) reveal();
    };
    const startupRender = terminal.onRender(painted);
    const resize = () => {
      if (!visibleRef.current) return;
      try {
        fitter.fit();
        if (ws.readyState === WebSocket.OPEN)
          ws.send(
            JSON.stringify({
              type: "resize",
              cols: terminal.cols,
              rows: terminal.rows,
            }),
          );
      } catch {}
    };
    ws.onopen = () => {
      if (disposed) return;
      stableTimer = setTimeout(() => { reconnect.current.failures = 0; }, 10000);
      setConnected(true);
      resize();
      if (startupVisible && visibleRef.current && focusedRef.current && document.activeElement === document.body) terminal.focus();
    };
    let historyFrame = false, replayingHistory = false;
    const clipboardHandler = terminal.parser.registerOscHandler(52, async (data) => {
      if (disposed || replayingHistory || !visibleRef.current || !focusedRef.current || !box.current?.contains(document.activeElement)) return true;
      const text = terminalClipboardText(data);
      if (text === undefined) return true;
      try {
        await writeClipboard(text);
        if (!disposed) onStatus("已复制终端选中文本");
      } catch { if (!disposed) onStatus("无法写入本机剪贴板"); }
      return true;
    });
    const writeOutput = terminalOutput(terminal, () => {
      // Detach once even if the close handshake is delayed.
      ws.onmessage = null;
      ws.onclose = null;
      ws.close();
      disconnected(1013);
    });
    ws.onmessage = (event) => {
      if (disposed) return;
      if (typeof event.data === "string") {
        let state;
        try { state = JSON.parse(event.data); } catch { return; }
        if (state.type === "cli-startup") {
          startupPending = state.pending;
          terminal.refresh(0, terminal.rows - 1);
        }
        if (state.type === "history") historyFrame = true;
        return;
      }
      if (historyFrame) {
        historyFrame = false;
        replayingHistory = true;
        // History includes old device/color queries. Answering them again can
        // overflow the remote PTY input queue and close the new connection.
        // Keep input disabled until xterm has finished parsing the replay;
        // subsequent live output must still receive normal terminal replies.
        terminal.options.disableStdin = true;
        writeOutput(new Uint8Array(event.data), () => {
          replayingHistory = false;
          if (!disposed) terminal.options.disableStdin = false;
        });
      } else writeOutput(new Uint8Array(event.data));
    };
    const disconnected = (code) => {
      if (disposed) return;
      clearTimeout(stableTimer);
      setConnected(false);
      reveal();
      if (closedRef.current || ![1006, 1013].includes(code) || reconnect.current.failures >= 3) return;
      // A fresh viewer gets an atomic history snapshot, never a new PTY.
      const delay = 300 * 2 ** reconnect.current.failures++;
      retryTimer = setTimeout(() => {
        if (!disposed && !closedRef.current) setAttempt((v) => v + 1);
      }, delay);
    };
    ws.onclose = ({ code }) => disconnected(code);
    let inputTimer = null, pendingInput = [];
    const send = (data) => {
      if (disposed || ws.readyState !== WebSocket.OPEN) throw new Error("终端已断开，请重新连接后重试");
      // A redraw can produce several synchronous device replies. Preserve
      // byte order but send each event-loop batch as one PTY input message.
      pendingInput.push(data);
      if (inputTimer === null) inputTimer = setTimeout(() => {
        inputTimer = null;
        const data = pendingInput.join("");
        pendingInput = [];
        if (!disposed && ws.readyState === WebSocket.OPEN)
          ws.send(JSON.stringify({ type: "input", data }));
      }, 0);
    };
    terminal.onData((data) => {
      if (disposed || replayingHistory) return;
      if (emittingPaste) send(data);
      else void enqueue(() => send(data)).catch(() => {});
    });
    const receive = (content) => {
      // Attach rejection immediately, even while another image is in flight.
      const ready = Promise.resolve(content).then(value => ({ value }), error => ({ error }));
      onStatus("正在传递剪贴板内容…");
      void enqueue(async () => {
        const { value, error } = await ready;
        if (error) throw error;
        if (disposed || !visibleRef.current || !focusedRef.current || ws.readyState !== WebSocket.OPEN) throw new Error("终端已切换或断开，请重新粘贴");
        let text = value.text || "";
        if (value.files || value.fileSelection) {
          const result = await sendFiles(value, "terminal", session.id, { valid: () => !disposed && visibleRef.current && focusedRef.current && ws.readyState === WebSocket.OPEN });
          text = shellFilePaths(result.paths);
        }
        if (value.png) {
          const result = await sendImage(value, "terminal", session.id, { valid: () => !disposed && visibleRef.current && focusedRef.current && ws.readyState === WebSocket.OPEN });
          text = shellFilePaths([result.path]);
        }
        if (disposed || !visibleRef.current || !focusedRef.current) throw new Error("终端已切换，请回到原终端重新粘贴");
        // Honor xterm's bracketed-paste mode without enqueuing behind this job.
        emittingPaste = true;
        try { terminal.paste(text); } finally { emittingPaste = false; }
        onStatus(value.png || value.files || value.fileSelection ? "附件已保存到 CCBox，路径已插入终端" : "已粘贴");
      }).catch((error) => { if (!disposed) onStatus(error.message); });
    };
    const host = box.current;
    const onPaste = (event) => {
      if (!visibleRef.current || !focusedRef.current) return;
      event.preventDefault(); event.stopImmediatePropagation();
      const files = transferFiles(event.clipboardData);
      if (files.length === 1 && files[0].type.startsWith("image/")) receive(imagePayload(files[0]));
      else if (files.length) receive({ files });
      else if (event.clipboardData?.types.includes("text/plain")) receive({ text: event.clipboardData.getData("text/plain") });
    };
    const onDragOver = (event) => {
      if (!visibleRef.current || !hasFiles(event.dataTransfer)) return;
      event.preventDefault(); event.dataTransfer.dropEffect = "copy";
    };
    const onDrop = (event) => {
      if (!visibleRef.current || !hasFiles(event.dataTransfer)) return;
      event.preventDefault(); event.stopPropagation();
      receive({ files: transferFiles(event.dataTransfer), kind: "drop" });
      terminal.focus();
    };
    host.addEventListener("paste", onPaste, true);
    host.addEventListener("dragover", onDragOver);
    host.addEventListener("drop", onDrop);
    const copySelection = () => {
      const text = terminal.getSelection();
      if (!text) {
        // Claude owns its TUI selection while mouse reporting is enabled. CSI-u
        // preserves Ctrl+Shift+C, which cannot be represented as plain Ctrl+C.
        if (terminal.modes.mouseTrackingMode !== "none")
          void enqueue(() => send("\x1b[99;6u")).catch(() => {});
        onStatus(terminal.modes.mouseTrackingMode === "none"
          ? "请先拖选要复制的终端文字"
          : `当前程序接管了鼠标。请按住 ${isMac ? "Option" : "Shift"} 拖选文字，再复制。`);
        return;
      }
      void writeClipboard(text)
        .then(() => onStatus("已复制终端选中文本"))
        .catch(() => onStatus("无法写入本机剪贴板"));
    };
    const onCopy = (event) => {
      if (!visibleRef.current || !focusedRef.current) return;
      event.preventDefault(); event.stopImmediatePropagation();
      const text = terminal.getSelection();
      if (text) event.clipboardData?.setData("text/plain", text);
      copySelection();
    };
    host.addEventListener("copy", onCopy, true);
    onControls?.({
      focus: focusInput,
      edit(action) {
        if (!box.current?.contains(document.activeElement)) return false;
        if (action === "copy") {
          copySelection();
          return true;
        }
        if (action === "paste") {
          receive(readClipboardContent());
          return true;
        }
        if (action === "selectAll") {
          terminal.selectAll();
          return true;
        }
        return false;
      },
    });
    terminal.attachCustomKeyEventHandler((event) => {
      if (event.key === "Enter" && event.shiftKey && !event.metaKey && !event.ctrlKey && !event.altKey &&
          !event.isComposing && event.keyCode !== 229) {
        event.preventDefault();
        if (event.type === "keydown") {
          // Bracketed insertion adds a line inside shell/CLI editors. Programs
          // without paste mode receive the distinct CSI-u Shift+Enter key.
          void enqueue(() => send(terminal.modes.bracketedPasteMode
            ? "\x1b[200~\n\x1b[201~" : "\x1b[13;2u")).catch(() => {});
        }
        return false;
      }
      if (event.type !== "keydown") return true;
      const claudeImagePaste = ((session.terminalKind || session.kind) === "claude" || session.cli_session_id) &&
        event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey && event.key.toLowerCase() === "v";
      if (claudeImagePaste && nativeAvailable()) {
        event.preventDefault();
        receive(readClipboardContent());
        return false;
      }
      if (!terminalModifier(event)) return true;
      const key = event.key.toLowerCase();
      if (key === "c") {
        event.preventDefault();
        copySelection();
        return false;
      }
      if (key === "v") {
        if (!nativeAvailable()) return true;
        event.preventDefault();
        receive(readClipboardContent());
        return false;
      }
      if (key === "a") {
        event.preventDefault();
        terminal.selectAll();
        return false;
      }
      if (["+", "=", "-"].includes(key)) {
        event.preventDefault();
        terminal.options.fontSize = Math.max(
          10,
          Math.min(26, terminal.options.fontSize + (key === "-" ? -1 : 1)),
        );
        resize();
        return false;
      }
      return !terminalModifier(event);
    });
    const observer = new ResizeObserver(resize);
    observer.observe(box.current);
    resize();
    return () => {
      disposed = true;
      clearTimeout(inputTimer);
      clearTimeout(retryTimer);
      clearTimeout(stableTimer);
      pendingInput = [];
      clearTimeout(startupTimer);
      revealStartup.current = null;
      startupRender.dispose();
      clipboardHandler.dispose();
      host.removeEventListener("paste", onPaste, true);
      host.removeEventListener("copy", onCopy, true);
      host.removeEventListener("dragover", onDragOver);
      host.removeEventListener("drop", onDrop);
      onControls?.(null);
      observer.disconnect();
      ws.close();
      terminal.dispose();
      instance.current = null;
    };
  }, [session.id, attempt]);
  useEffect(() => {
    if (visible) {
      fit.current?.fit();
      if (focused && !preparing && document.activeElement === document.body) focusInput();
      const ws = socket.current,
        t = instance.current;
      if (ws?.readyState === WebSocket.OPEN && t)
        ws.send(JSON.stringify({ type: "resize", cols: t.cols, rows: t.rows }));
    }
  }, [visible, focused, preparing]);
  useEffect(() => {
    if (!instance.current) return;
    instance.current.options.theme = terminalTheme(theme, variant);
    instance.current.options.fontFamily = theme.fonts.code || systemCodeFont;
    instance.current.options.fontSize = appearance.codeFontSize;
    if (visibleRef.current) fit.current?.fit();
  }, [theme, variant, appearance.codeFontSize]);
  return (
    <div className={`terminal-view ${visible ? "" : "concealed"}`} onClick={event => {
      if (event.target === event.currentTarget || event.target === box.current || event.target === instance.current?.textarea) focusInput();
    }}>
      {session.workspace_notice && <p className="connection-banner" role="status">{session.workspace_notice}</p>}
      {visible && session.cli_session_id && <SessionAccount id={session.cli_session_id} request={terminalAccountRequest} compact
        onChanged={onAccountChanged} />}
      <div className={`terminal-host ${preparing ? "terminal-preparing" : ""}`} ref={box} aria-hidden={preparing || undefined} />
      {preparing && (
        <div className="terminal-startup" role="status">
          <span>正在准备 Claude 会话…</span>
          <button onClick={() => revealStartup.current?.()}>显示启动过程</button>
        </div>
      )}
      {!connected && (
        <div className="terminal-note">
          {session.closed
            ? "终端会话已结束。可点击项目右侧的终端图标新建终端。"
            : "正在连接终端…"}
          {!session.closed && (
            <button onClick={() => { reconnect.current.failures = 0; setAttempt((v) => v + 1); }}>
              <RefreshCw size={13} />
              重新连接
            </button>
          )}
        </div>
      )}
    </div>
  );
}

export { Modal } from "./modal";
