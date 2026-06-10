package httpapi

import (
	"net/http"
	"time"

	apprbac "github.com/sunzinet/edigo/internal/app/rbac"
	"github.com/sunzinet/edigo/internal/domain/rbac"
)

type ruleDTO struct {
	Actions      []string `json:"actions"`
	PathPrefix   string   `json:"path_prefix,omitempty"`
	ContentTypes []string `json:"content_types,omitempty"`
}

type roleDTO struct {
	ID        string    `json:"id"`
	SpaceID   string    `json:"space_id"`
	Name      string    `json:"name"`
	Rules     []ruleDTO `json:"rules"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toRoleDTO(r rbac.Role) roleDTO {
	rules := make([]ruleDTO, len(r.Rules))
	for i, rule := range r.Rules {
		actions := make([]string, len(rule.Actions))
		for j, a := range rule.Actions {
			actions[j] = string(a)
		}
		rules[i] = ruleDTO{Actions: actions, PathPrefix: rule.PathPrefix, ContentTypes: rule.ContentTypes}
	}
	return roleDTO{ID: r.ID, SpaceID: r.SpaceID, Name: r.Name, Rules: rules, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func fromRuleDTOs(rules []ruleDTO) []rbac.Rule {
	out := make([]rbac.Rule, len(rules))
	for i, r := range rules {
		actions := make([]rbac.Action, len(r.Actions))
		for j, a := range r.Actions {
			actions[j] = rbac.Action(a)
		}
		out[i] = rbac.Rule{Actions: actions, PathPrefix: r.PathPrefix, ContentTypes: r.ContentTypes}
	}
	return out
}

type roleHandlers struct {
	svc *apprbac.Service
	log logger
}

func (h *roleHandlers) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string    `json:"name"`
		Rules []ruleDTO `json:"rules"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	role, err := h.svc.CreateRole(r.Context(), apprbac.RoleCmd{
		SpaceID: r.PathValue("spaceId"), Name: body.Name, Rules: fromRuleDTOs(body.Rules),
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toRoleDTO(role))
}

func (h *roleHandlers) update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name  string    `json:"name"`
		Rules []ruleDTO `json:"rules"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	role, err := h.svc.UpdateRole(r.Context(), apprbac.RoleCmd{
		SpaceID: r.PathValue("spaceId"), ID: r.PathValue("roleId"),
		Name: body.Name, Rules: fromRuleDTOs(body.Rules),
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toRoleDTO(role))
}

func (h *roleHandlers) get(w http.ResponseWriter, r *http.Request) {
	role, err := h.svc.GetRole(r.Context(), r.PathValue("spaceId"), r.PathValue("roleId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toRoleDTO(role))
}

func (h *roleHandlers) list(w http.ResponseWriter, r *http.Request) {
	roles, err := h.svc.ListRoles(r.Context(), r.PathValue("spaceId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]roleDTO, 0, len(roles))
	for _, role := range roles {
		out = append(out, toRoleDTO(role))
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": out})
}

func (h *roleHandlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteRole(r.Context(), r.PathValue("spaceId"), r.PathValue("roleId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type memberHandlers struct {
	svc *apprbac.Service
	log logger
}

type memberDTO struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	UserEmail string    `json:"user_email,omitempty"`
	UserName  string    `json:"user_name,omitempty"`
	RoleID    string    `json:"role_id"`
	RoleName  string    `json:"role_name,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

func toMemberDTO(m apprbac.Membership) memberDTO {
	return memberDTO{ID: m.ID, UserID: m.UserID, UserEmail: m.UserEmail, UserName: m.UserName, RoleID: m.RoleID, RoleName: m.RoleName, CreatedAt: m.CreatedAt}
}

func (h *memberHandlers) add(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID string `json:"user_id"`
		RoleID string `json:"role_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	m, err := h.svc.AddMember(r.Context(), apprbac.AddMemberCmd{
		SpaceID: r.PathValue("spaceId"), UserID: body.UserID, RoleID: body.RoleID,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toMemberDTO(m))
}

func (h *memberHandlers) list(w http.ResponseWriter, r *http.Request) {
	members, err := h.svc.ListMembers(r.Context(), r.PathValue("spaceId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]memberDTO, 0, len(members))
	for _, m := range members {
		out = append(out, toMemberDTO(m))
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": out})
}

func (h *memberHandlers) remove(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RemoveMember(r.Context(), r.PathValue("spaceId"), r.PathValue("memberId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
