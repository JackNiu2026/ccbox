package workbench

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"
)

// Drain short bursts without waiting for another read. PTY chunks are
// shared with other viewers, so never append into the original backing array.
func terminalBatch(first []byte, output <-chan []byte) []byte {
	if len(output) == 0 {
		return first
	}
	batch := append([]byte(nil), first...)
	for len(batch) < 48<<10 {
		select {
		case chunk, ok := <-output:
			if !ok {
				return batch
			}
			batch = append(batch, chunk...)
		default:
			return batch
		}
	}
	return batch
}

func (s *Server) listTerminals(w http.ResponseWriter, r *http.Request) {
	jsonReply(w, s.terminalSummaries())
}

func (s *Server) newTerminal(w http.ResponseWriter, r *http.Request) {
	var input terminalRequest
	if !readJSON(w, r, &input) {
		return
	}
	input.BrowserAssist = input.BrowserAssist && input.Kind == "claude" && s.allowBrowserAssist(r)
	session, err := s.createTerminal(input)
	switch {
	case errors.Is(err, errTerminalsClosed):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, errTerminalBusy), errors.Is(err, errTerminalNotReady), errors.Is(err, errTerminalLimit):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, errTerminalStart):
		http.Error(w, err.Error(), http.StatusInternalServerError)
	case err != nil:
		requestError(w, err)
	default:
		jsonReply(w, session.summary())
	}
}

func (s *Server) closeTerminal(w http.ResponseWriter, r *http.Request) {
	if terminal := s.terminals.get(r.PathValue("id")); terminal != nil {
		if r.URL.Query().Get("dismiss") == "1" {
			if !terminal.ended() {
				http.Error(w, "运行中的终端不能以已结束状态关闭", http.StatusConflict)
				return
			}
			s.terminals.remove(terminal.id)
			jsonReply(w, map[string]bool{"ok": true})
			return
		}
		if id, _ := terminal.summary()["cli_session_id"].(string); id != "" {
			err := s.setSessionArchived(id, true, nil)
			if err == nil {
				jsonReply(w, map[string]bool{"ok": true})
				return
			}
			if !errors.Is(err, os.ErrNotExist) {
				requestError(w, err)
				return
			}
		}
	}
	s.terminals.remove(r.PathValue("id"))
	jsonReply(w, map[string]bool{"ok": true})
}

func (s *Server) terminalStream(w http.ResponseWriter, r *http.Request) {
	session := s.terminals.get(r.PathValue("id"))
	if session == nil {
		http.NotFound(w, r)
		return
	}
	ws, err := s.upgrade(w, r)
	if err != nil {
		return
	}
	defer ws.Close()
	ws.SetReadLimit(1 << 20)
	subscription := session.subscribe()
	defer subscription.Close()
	if subscription.CLIStartup != nil {
		_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := ws.WriteJSON(map[string]any{"type": "cli-startup", "pending": subscription.CLIStarting}); err != nil {
			return
		}
	}
	if len(subscription.History) > 0 {
		_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
		// Replayed output must render without repeating clipboard side effects.
		if err := ws.WriteJSON(map[string]string{"type": "history"}); err != nil {
			return
		}
		if err := ws.WriteMessage(websocket.BinaryMessage, subscription.History); err != nil {
			return
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer ws.Close()
		startup := subscription.CLIStartup
		if !subscription.CLIStarting {
			startup = nil
		}
		for {
			select {
			case <-startup:
				startup = nil
				_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if ws.WriteJSON(map[string]any{"type": "cli-startup", "pending": false}) != nil {
					return
				}
			case chunk, ok := <-subscription.Output:
				if !ok {
					// A full subscriber queue drops only this viewer. Tell it
					// to re-subscribe; a completed PTY must never retry.
					session.mu.Lock()
					ended := session.closed
					session.mu.Unlock()
					code := websocket.CloseTryAgainLater
					if ended {
						code = websocket.CloseNormalClosure
					}
					_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, ""), time.Now().Add(time.Second))
					return
				}
				_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if ws.WriteMessage(websocket.BinaryMessage, terminalBatch(chunk, subscription.Output)) != nil {
					return
				}
			}
		}
	}()
	defer func() {
		subscription.Close()
		_ = ws.Close()
		<-done
	}()
	for {
		_, data, err := ws.ReadMessage()
		if err != nil {
			return
		}
		var input struct {
			Type string `json:"type"`
			Data string `json:"data"`
			Cols uint16 `json:"cols"`
			Rows uint16 `json:"rows"`
		}
		if json.Unmarshal(data, &input) != nil {
			continue
		}
		switch input.Type {
		case "input":
			if err := session.enqueueInput(r.Context(), input.Data); err != nil {
				return
			}
		case "resize":
			if input.Cols > 1 && input.Cols < 600 && input.Rows > 1 && input.Rows < 400 {
				if err := session.file.Resize(input.Cols, input.Rows); err != nil {
					return
				}
			}
		}
	}
}
