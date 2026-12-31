package api

import (
	"net/http"
	"time"

	"querynest/internal/config"
)

// validateGroupRef 校验分组引用：空表示不分组，否则必须存在且种类匹配。
func (s *Server) validateGroupRef(kind, id string) error {
	if id == "" {
		return nil
	}
	g, ok := s.store.Group(id)
	if !ok || g.Kind != kind {
		return badRequest("分组不存在或类型不匹配")
	}
	return nil
}

func (s *Server) groupNameTaken(kind, name, excludeID string) bool {
	for _, g := range s.store.Groups(kind) {
		if g.Name == name && g.ID != excludeID {
			return true
		}
	}
	return false
}

func (s *Server) handleListGroups(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind != "" && kind != config.GroupKindConnection && kind != config.GroupKindQuery {
		respondError(w, badRequest("分组类型只能是 connection 或 query"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": s.store.Groups(kind)})
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	if body.Kind != config.GroupKindConnection && body.Kind != config.GroupKindQuery {
		respondError(w, badRequest("分组类型只能是 connection 或 query"))
		return
	}
	name, err := config.NormalizeGroupName(body.Name)
	if err != nil {
		respondError(w, badRequest(err.Error()))
		return
	}
	if s.groupNameTaken(body.Kind, name, "") {
		respondError(w, badRequest("分组名称已存在"))
		return
	}
	g := config.Group{
		ID:        config.NewID("grp"),
		Kind:      body.Kind,
		Name:      name,
		SortOrder: len(s.store.Groups(body.Kind)),
		CreatedAt: time.Now(),
	}
	if err := s.store.SaveGroup(g); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"group": g})
}

func (s *Server) handleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, ok := s.store.Group(id)
	if !ok {
		respondError(w, notFound("分组不存在"))
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeBody(r, &body); err != nil {
		respondError(w, err)
		return
	}
	name, err := config.NormalizeGroupName(body.Name)
	if err != nil {
		respondError(w, badRequest(err.Error()))
		return
	}
	if s.groupNameTaken(g.Kind, name, id) {
		respondError(w, badRequest("分组名称已存在"))
		return
	}
	g.Name = name
	if err := s.store.SaveGroup(g); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group": g})
}

func (s *Server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := s.store.Group(id); !ok {
		respondError(w, notFound("分组不存在"))
		return
	}
	if err := s.store.DeleteGroup(id); err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
