package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hwhang0917/local-eml/internal/netguard"
)

// Ask AI: a chat that answers questions about the archive with a model the
// user runs themselves in Ollama. The model only ever gets the MCP tools
// (see mcp_tools.go), over an in-memory connection, so it can read and
// search but never change or send anything, and secret masking applies as it
// does for outside agents. Every request goes to a server on this computer:
// the client is netguard.LoopbackClient, which refuses any other address and
// keeps working in Offline mode.

// settingAI holds the Ask AI switch, server address and model as JSON. It is
// not restorable from a backup: a crafted snapshot must not point the chat,
// and so the user's mail, at a server of someone else's choosing.
const settingAI = "ai"

// defaultOllamaURL is where Ollama listens out of the box.
const defaultOllamaURL = "http://127.0.0.1:11434"

const (
	// aiMaxRounds bounds tool calls per question: a small model can loop.
	aiMaxRounds = 8
	// aiToolChars cuts a tool result handed back to the model. The MCP
	// tools return up to 100,000 characters for agents with large
	// contexts; a local model's context is far smaller.
	aiToolChars = 12000
	// aiContext is the context window asked of Ollama, in tokens. Its own
	// default (4,096 on older versions) is too small for a read email.
	aiContext = 16384
	// aiMaxMessages and aiMaxChars bound what a chat request may carry.
	aiMaxMessages = 100
	aiMaxChars    = 200000
)

// aiSystemPrompt is added to the MCP server's own instructions.
const aiSystemPrompt = `You are the assistant inside Local Eml. Answer the user's questions about their email
archive by calling the tools; never invent messages, senders or dates. Search first, then read the
messages that look relevant before you answer. If nothing is found, say so.
Reply in the language the user writes in, briefly, in Markdown.
When you mention a message, link it as [its subject](/email/ID) with the id the tools gave you.
Today is %s.`

// aiConfig is the saved Ask AI setting.
type aiConfig struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Model   string `json:"model"`
}

func (s *Server) aiConfig(ctx context.Context) (aiConfig, error) {
	c := aiConfig{URL: defaultOllamaURL}
	v, err := s.Store.GetSetting(ctx, settingAI)
	if err != nil || v == "" {
		return c, err
	}
	if err := json.Unmarshal([]byte(v), &c); err != nil {
		return aiConfig{URL: defaultOllamaURL}, nil
	}
	if c.URL == "" {
		c.URL = defaultOllamaURL
	}
	return c, nil
}

var errAINotLocal = errors.New("the AI server must be on this computer: use http://127.0.0.1:<port> or http://localhost:<port>")

// checkAIURL accepts only an http(s) address on this computer, and returns
// it without a trailing slash. netguard.LoopbackClient refuses anything else
// anyway; this gives a clear message when the address is saved.
func checkAIURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", errAINotLocal
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); (ip == nil || !ip.IsLoopback()) && !strings.EqualFold(host, "localhost") {
		return "", errAINotLocal
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errAINotLocal
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// aiInfo is what GET and PUT /api/ai return.
type aiInfo struct {
	aiConfig
	// MaskSecrets mirrors the AI agents setting, which applies here too.
	MaskSecrets bool `json:"mask_secrets"`
}

func (s *Server) aiInfo(c aiConfig) aiInfo {
	return aiInfo{aiConfig: c, MaskSecrets: s.mcpMasker().on}
}

// GET /api/ai
func (s *Server) handleGetAI(w http.ResponseWriter, r *http.Request) {
	c, err := s.aiConfig(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, s.aiInfo(c))
}

// PUT /api/ai  {"enabled"?, "url"?, "model"?}
func (s *Server) handlePutAI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled *bool   `json:"enabled"`
		URL     *string `json:"url"`
		Model   *string `json:"model"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	c, err := s.aiConfig(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if body.Enabled != nil {
		c.Enabled = *body.Enabled
	}
	if body.URL != nil {
		u, err := checkAIURL(*body.URL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		c.URL = u
	}
	if body.Model != nil {
		m := strings.TrimSpace(*body.Model)
		if len(m) > 200 {
			http.Error(w, "model name is too long", http.StatusBadRequest)
			return
		}
		c.Model = m
	}
	b, _ := json.Marshal(c)
	if err := s.Store.SetSetting(r.Context(), settingAI, string(b)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	slog.Info("ask ai settings changed", "enabled", c.Enabled)
	writeJSON(w, http.StatusOK, s.aiInfo(c))
}

// aiClient talks to the model server. No overall timeout: an answer can take
// minutes on a CPU; the request's context ends it when the user stops.
var aiClient = netguard.LoopbackClient(0)

// aiModel is one model the server has installed.
type aiModel struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Family string `json:"family,omitempty"`
	Params string `json:"parameter_size,omitempty"`
}

// GET /api/ai/models asks the model server which models it has. A server
// that isn't running is a normal answer (reachable: false), not an error.
func (s *Server) handleAIModels(w http.ResponseWriter, r *http.Request) {
	c, err := s.aiConfig(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	models, err := listOllamaModels(r.Context(), c.URL)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"reachable": false, "error": err.Error(), "models": []aiModel{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reachable": true, "models": models})
}

func listOllamaModels(ctx context.Context, base string) ([]aiModel, error) {
	if _, err := checkAIURL(base); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := aiClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach %s: is Ollama running?", base)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", base, resp.Status)
	}
	var tags struct {
		Models []struct {
			Name    string `json:"name"`
			Size    int64  `json:"size"`
			Details struct {
				Family        string `json:"family"`
				ParameterSize string `json:"parameter_size"`
			} `json:"details"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&tags); err != nil {
		return nil, fmt.Errorf("%s did not answer like Ollama: %v", base, err)
	}
	out := make([]aiModel, 0, len(tags.Models))
	for _, m := range tags.Models {
		out = append(out, aiModel{Name: m.Name, Size: m.Size, Family: m.Details.Family, Params: m.Details.ParameterSize})
	}
	return out, nil
}

// Ollama chat wire types.
type ollamaMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
	ToolName  string           `json:"tool_name,omitempty"`
}

type ollamaToolCall struct {
	Function struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	} `json:"function"`
}

type ollamaTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Parameters  any    `json:"parameters"`
	} `json:"function"`
}

// aiEvent is one line of the chat stream sent to the browser.
type aiEvent struct {
	Type string `json:"type"` // text, tool, sources, error, done
	Text string `json:"text,omitempty"`
	Tool string `json:"tool,omitempty"`
	// Args are the tool's arguments, shown so the user sees what was searched.
	Args map[string]any `json:"args,omitempty"`
	// Sources are messages the tools returned, for links under the answer.
	Sources []aiSource `json:"sources,omitempty"`
}

type aiSource struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	From    string `json:"from,omitempty"`
	Date    string `json:"date,omitempty"`
}

// POST /api/ai/chat  {"messages": [{"role": "user"|"assistant", "content": "..."}]}
//
// Streams newline-delimited JSON events (aiEvent) while the model answers.
// The conversation lives in the browser tab; nothing of it is stored here.
func (s *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Messages []ollamaMessage `json:"messages"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2*aiMaxChars)
	if !decodeJSON(w, r, &body) {
		return
	}
	n := 0
	for _, m := range body.Messages {
		if m.Role != "user" && m.Role != "assistant" {
			http.Error(w, "messages must be from the user or the assistant", http.StatusBadRequest)
			return
		}
		n += len(m.Content)
	}
	if len(body.Messages) == 0 || len(body.Messages) > aiMaxMessages || n > aiMaxChars ||
		body.Messages[len(body.Messages)-1].Role != "user" {
		http.Error(w, "send 1 to 100 messages, ending with the user's", http.StatusBadRequest)
		return
	}
	c, err := s.aiConfig(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !c.Enabled || c.Model == "" {
		http.Error(w, "Ask AI is off. Turn it on and pick a model in Settings → Local AI.", http.StatusConflict)
		return
	}
	if _, err := checkAIURL(c.URL); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	enc := json.NewEncoder(w)
	send := func(e aiEvent) {
		_ = enc.Encode(e)
		_ = rc.Flush()
	}
	start := time.Now()
	rounds, err := s.runAIChat(r.Context(), c, body.Messages, send)
	switch {
	case errors.Is(err, context.Canceled):
		slog.Info("ask ai stopped", "rounds", rounds)
		return
	case err != nil:
		slog.Warn("ask ai failed", "rounds", rounds, "err", err)
		send(aiEvent{Type: "error", Text: err.Error()})
	default:
		// Never the question or the answer: they say what the user looks for.
		slog.Info("ask ai answered", "rounds", rounds, "ms", time.Since(start).Milliseconds())
	}
	send(aiEvent{Type: "done"})
}

// runAIChat runs the tool loop: ask the model, run the tools it calls, hand
// back the results, until it answers in words.
func (s *Server) runAIChat(ctx context.Context, c aiConfig, history []ollamaMessage, send func(aiEvent)) (int, error) {
	session, tools, err := s.aiToolSession(ctx)
	if err != nil {
		return 0, err
	}
	defer session.Close()

	msgs := make([]ollamaMessage, 0, len(history)+1)
	msgs = append(msgs, ollamaMessage{Role: "system",
		Content: mcpInstructions + "\n\n" + fmt.Sprintf(aiSystemPrompt, time.Now().Format("2006-01-02 (Monday)"))})
	for _, m := range history {
		msgs = append(msgs, ollamaMessage{Role: m.Role, Content: m.Content})
	}
	seen := map[string]bool{}
	for round := 1; round <= aiMaxRounds; round++ {
		// The last round gets no tools, so the model has to answer.
		offer := tools
		if round == aiMaxRounds {
			offer = nil
		}
		reply, err := ollamaChat(ctx, c, msgs, offer, func(text string) { send(aiEvent{Type: "text", Text: text}) })
		if err != nil {
			return round, err
		}
		msgs = append(msgs, reply)
		if len(reply.ToolCalls) == 0 || offer == nil {
			return round, nil
		}
		for _, call := range reply.ToolCalls {
			name := call.Function.Name
			send(aiEvent{Type: "tool", Tool: name, Args: call.Function.Arguments})
			text, sources := callAITool(ctx, session, name, call.Function.Arguments)
			var fresh []aiSource
			for _, src := range sources {
				if !seen[src.ID] {
					seen[src.ID] = true
					fresh = append(fresh, src)
				}
			}
			if len(fresh) > 0 {
				send(aiEvent{Type: "sources", Sources: fresh})
			}
			msgs = append(msgs, ollamaMessage{Role: "tool", ToolName: name, Content: text})
		}
		if err := ctx.Err(); err != nil {
			return round, err
		}
	}
	return aiMaxRounds, nil
}

// aiToolSession connects an MCP client to this server's own MCP tools in
// memory and lists them in the form Ollama takes.
func (s *Server) aiToolSession(ctx context.Context) (*mcp.ClientSession, []ollamaTool, error) {
	ct, st := mcp.NewInMemoryTransports()
	if _, err := s.NewMCPServer().Connect(ctx, st, nil); err != nil {
		return nil, nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "local-eml-ask", Version: s.Version}, nil)
	session, err := client.Connect(ctx, ct, nil)
	if err != nil {
		return nil, nil, err
	}
	list, err := session.ListTools(ctx, nil)
	if err != nil {
		session.Close()
		return nil, nil, err
	}
	tools := make([]ollamaTool, 0, len(list.Tools))
	for _, t := range list.Tools {
		var ot ollamaTool
		ot.Type = "function"
		ot.Function.Name = t.Name
		ot.Function.Description = t.Description
		ot.Function.Parameters = t.InputSchema
		tools = append(tools, ot)
	}
	return session, tools, nil
}

// callAITool runs one tool and returns what to hand the model, plus the
// messages it mentions. A failed call goes back to the model as text, so it
// can correct itself (a wrong id, say) instead of ending the answer.
func callAITool(ctx context.Context, session *mcp.ClientSession, name string, args map[string]any) (string, []aiSource) {
	if args == nil {
		args = map[string]any{}
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "error: " + err.Error(), nil
	}
	var text string
	if res.StructuredContent != nil && !res.IsError {
		b, _ := json.Marshal(res.StructuredContent)
		text = string(b)
	} else {
		var sb strings.Builder
		for _, c := range res.Content {
			if t, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(t.Text)
			}
		}
		text = sb.String()
		if res.IsError {
			text = "error: " + text
		}
	}
	var sources []aiSource
	if !res.IsError {
		sources = findSources(res.StructuredContent, nil)
	}
	if r := []rune(text); len(r) > aiToolChars {
		text = string(r[:aiToolChars]) + "\n[cut here: ask for a smaller page or use offset to read on]"
	}
	return text, sources
}

// findSources walks a tool result for message entries (an id that looks like
// a message hash next to a subject).
func findSources(v any, out []aiSource) []aiSource {
	switch t := v.(type) {
	case map[string]any:
		id, _ := t["id"].(string)
		subject, hasSubject := t["subject"].(string)
		if len(id) == shaHexLen && hasSubject {
			from, _ := t["from"].(string)
			date, _ := t["date"].(string)
			out = append(out, aiSource{ID: id, Subject: subject, From: from, Date: date})
		}
		for _, x := range t {
			out = findSources(x, out)
		}
	case []any:
		for _, x := range t {
			out = findSources(x, out)
		}
	}
	return out
}

// ollamaChat sends one turn to Ollama and streams the words of its reply to
// onText. It returns the whole reply, tool calls included.
func ollamaChat(ctx context.Context, c aiConfig, msgs []ollamaMessage, tools []ollamaTool, onText func(string)) (ollamaMessage, error) {
	payload := map[string]any{
		"model":    c.Model,
		"messages": msgs,
		"stream":   true,
		"options":  map[string]any{"num_ctx": aiContext},
	}
	if len(tools) > 0 {
		payload["tools"] = tools
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return ollamaMessage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/api/chat", bytes.NewReader(b))
	if err != nil {
		return ollamaMessage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := aiClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ollamaMessage{}, ctx.Err()
		}
		return ollamaMessage{}, fmt.Errorf("could not reach %s: is Ollama running?", c.URL)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(msg, &e) == nil && e.Error != "" {
			return ollamaMessage{}, fmt.Errorf("ollama: %s", e.Error)
		}
		return ollamaMessage{}, fmt.Errorf("ollama answered %s", resp.Status)
	}
	reply := ollamaMessage{Role: "assistant"}
	var content strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var chunk struct {
			Message ollamaMessage `json:"message"`
			Done    bool          `json:"done"`
			Error   string        `json:"error"`
		}
		if err := json.Unmarshal(line, &chunk); err != nil {
			return reply, fmt.Errorf("unexpected reply from ollama: %v", err)
		}
		if chunk.Error != "" {
			return reply, fmt.Errorf("ollama: %s", chunk.Error)
		}
		if t := chunk.Message.Content; t != "" {
			content.WriteString(t)
			onText(t)
		}
		reply.ToolCalls = append(reply.ToolCalls, chunk.Message.ToolCalls...)
		if chunk.Done {
			break
		}
	}
	if err := sc.Err(); err != nil {
		if ctx.Err() != nil {
			return reply, ctx.Err()
		}
		return reply, err
	}
	reply.Content = content.String()
	return reply, nil
}

// aiStatus is the Ask AI part of GET /api/session, so the nav can show the
// Ask page only once it is set up.
func (s *Server) aiStatus(ctx context.Context) map[string]bool {
	c, _ := s.aiConfig(ctx)
	return map[string]bool{"enabled": c.Enabled && c.Model != ""}
}
