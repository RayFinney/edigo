// Package remotehooks dispatches Before-hook invocations to registered
// remote (HTTP) hooks — the sync extension surface.
package remotehooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

const (
	maxResponseBytes = 1 << 20 // W8
	chainBudget      = 25 * time.Second
	maxVetoMessage   = 200 // W12
)

// mutableFields is the DEFAULT-DENY merge policy (W5): per hook point, the
// only cmd fields a remote hook may change. Everything else — SpaceID, ID,
// and any unknown response key — keeps the original value by construction.
// Empty list = veto/continue only.
var mutableFields = map[string][]string{
	"story.create":       {"Name", "Slug", "ParentID", "IsFolder", "ContentTypeID", "Position", "Content"},
	"story.update":       {"Name", "Content"},
	"story.move":         {"ParentID", "Position"},
	"story.delete":       {},
	"story.publish":      {},
	"story.unpublish":    {},
	"contenttype.create": {"Name", "Slug", "Kind", "Schema"},
	"contenttype.update": {"Name", "Schema"},
	"contenttype.delete": {},
	"asset.update":       {"Filename", "FolderID", "Alt"},
	"asset.delete":       {},
	"assetfolder.create": {"Name", "ParentID"},
	"assetfolder.update": {"Name", "ParentID"},
	"assetfolder.delete": {},
}

type HookSource interface {
	ListEnabled(ctx context.Context, spaceID, hookPoint string) ([]webhook.RemoteHook, error)
}

type Dispatcher struct {
	source    HookSource
	client    *http.Client // the SSRF-guarded client (W14)
	log       *slog.Logger
	allowHTTP bool
}

func NewDispatcher(source HookSource, client *http.Client, log *slog.Logger, allowHTTP bool) *Dispatcher {
	return &Dispatcher{source: source, client: client, log: log, allowHTTP: allowHTTP}
}

type wireRequest struct {
	HookPoint string          `json:"hook_point"`
	SpaceID   string          `json:"space_id"`
	Cmd       json.RawMessage `json:"cmd"`
}

type wireResponse struct {
	Action  string          `json:"action"` // continue | veto
	Message string          `json:"message,omitempty"`
	Cmd     json.RawMessage `json:"cmd,omitempty"`
}

// Before returns the registry hook for one allowlisted point. Registered
// after compile-time hooks (they run first — documented ordering, W21).
func (d *Dispatcher) Before(point string) app.BeforeHook {
	allowed, ok := mutableFields[point]
	if !ok {
		panic("remotehooks: " + point + " is not a dispatchable hook point")
	}
	return func(ctx context.Context, cmd any) (any, error) {
		original, err := json.Marshal(cmd)
		if err != nil {
			return cmd, nil // non-serializable cmd: nothing to dispatch
		}
		var cmdMap map[string]any
		if err := json.Unmarshal(original, &cmdMap); err != nil {
			return cmd, nil
		}
		spaceID, _ := cmdMap["SpaceID"].(string)
		if spaceID == "" {
			return cmd, nil
		}
		hooks, err := d.source.ListEnabled(ctx, spaceID, point)
		if err != nil {
			return nil, err // infra failure: the operation would fail anyway
		}
		if len(hooks) == 0 {
			return cmd, nil
		}
		chainCtx, cancel := context.WithTimeout(ctx, chainBudget)
		defer cancel()

		current := cmd
		for _, h := range hooks {
			payload, err := json.Marshal(wireRequest{HookPoint: point, SpaceID: spaceID, Cmd: mustJSON(cmdMap)})
			if err != nil {
				return nil, err
			}
			resp, callErr := d.call(chainCtx, h, payload)
			if callErr != nil {
				if h.FailureMode == webhook.FailureClosed {
					d.log.Warn("remote hook failed (closed)", "hook_id", h.ID, "point", point, "err", callErr)
					return nil, domain.NewValidation("hook", "extension unavailable")
				}
				// W20: fail-open skips are visible
				d.log.Warn("remote hook skipped (open)", "hook_id", h.ID, "point", point, "err", callErr)
				continue
			}
			if resp.Action == "veto" {
				return nil, domain.NewValidation("hook", sanitizeMessage(resp.Message))
			}
			if len(resp.Cmd) > 0 {
				var respMap map[string]any
				if err := json.Unmarshal(resp.Cmd, &respMap); err != nil {
					if h.FailureMode == webhook.FailureClosed {
						return nil, domain.NewValidation("hook", "extension unavailable")
					}
					d.log.Warn("remote hook returned malformed cmd (open)", "hook_id", h.ID)
					continue
				}
				// default-deny merge (W5): only allowlisted fields move
				for _, f := range allowed {
					if v, ok := respMap[f]; ok {
						cmdMap[f] = v
					}
				}
				rebuilt, err := rebuild(cmd, cmdMap)
				if err != nil {
					if h.FailureMode == webhook.FailureClosed {
						return nil, domain.NewValidation("hook", "extension unavailable")
					}
					d.log.Warn("remote hook mutation not applicable (open)", "hook_id", h.ID, "err", err)
					continue
				}
				current = rebuilt
			}
		}
		return current, nil
	}
}

// rebuild materializes the merged map back onto a fresh value of the
// original cmd's concrete type.
func rebuild(original any, merged map[string]any) (any, error) {
	b, err := json.Marshal(merged)
	if err != nil {
		return nil, err
	}
	fresh := reflect.New(reflect.TypeOf(original))
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(fresh.Interface()); err != nil {
		return nil, err
	}
	return fresh.Elem().Interface(), nil
}

func (d *Dispatcher) call(ctx context.Context, h webhook.RemoteHook, payload []byte) (wireResponse, error) {
	// W14: send-time scheme re-check
	u, err := url.Parse(h.URL)
	if err != nil || (u.Scheme != "https" && !(u.Scheme == "http" && d.allowHTTP)) {
		return wireResponse{}, errors.New("url scheme not permitted")
	}
	callCtx, cancel := context.WithTimeout(ctx, time.Duration(h.TimeoutMS)*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, h.URL, bytes.NewReader(payload))
	if err != nil {
		return wireResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "edigo-remote-hook")
	req.Header.Set("X-Edigo-Hook", h.HookPoint)
	req.Header.Set("X-Edigo-Signature", webhook.Sign(h.Secret, payload))

	resp, err := d.client.Do(req)
	if err != nil {
		return wireResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return wireResponse{}, fmt.Errorf("hook status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return wireResponse{}, err
	}
	if len(body) > maxResponseBytes { // W8
		return wireResponse{}, errors.New("hook response too large")
	}
	var out wireResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return wireResponse{}, err
	}
	if out.Action != "continue" && out.Action != "veto" {
		return wireResponse{}, errors.New("hook returned unknown action")
	}
	return out, nil
}

// sanitizeMessage bounds receiver-controlled veto text (W12); truncation
// lands on a rune boundary.
func sanitizeMessage(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if len(s) > maxVetoMessage {
		cut := maxVetoMessage
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	if strings.TrimSpace(s) == "" {
		return "vetoed by extension"
	}
	return s
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // map[string]any from prior unmarshal cannot fail
	}
	return b
}
