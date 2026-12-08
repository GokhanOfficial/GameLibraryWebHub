// SPDX-License-Identifier: AGPL-3.0-or-later

package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/GokhanOfficial/GeekGameLibrary/internal/auth"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/groups"
	"github.com/GokhanOfficial/GeekGameLibrary/internal/invites"
)

// groupsAPI holds the group and group-invite endpoints. Permission logic lives
// in the services; handlers parse input and shape output.
type groupsAPI struct {
	groups  *groups.Service
	invites *invites.Service
	log     *slog.Logger
}

func (g *groupsAPI) register(mux *http.ServeMux) {
	user := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	mux.Handle("GET /api/v1/groups", user(g.list))
	mux.Handle("POST /api/v1/groups", user(g.create))
	mux.Handle("GET /api/v1/groups/{id}", user(g.get))
	mux.Handle("PATCH /api/v1/groups/{id}", user(g.rename))
	mux.Handle("DELETE /api/v1/groups/{id}", user(g.delete))
	mux.Handle("POST /api/v1/groups/{id}/members", user(g.requestMember))
	mux.Handle("DELETE /api/v1/groups/{id}/members/{userId}", user(g.removeMember))
	mux.Handle("POST /api/v1/groups/{id}/owner", user(g.transfer))
	mux.Handle("GET /api/v1/groups/{id}/invites", user(g.listInvites))
	mux.Handle("POST /api/v1/groups/{id}/invites", user(g.createInvite))
	mux.Handle("DELETE /api/v1/groups/{id}/invites/{inviteId}", user(g.revokeInvite))
	mux.Handle("GET /api/v1/group-requests", user(g.listRequests))
	mux.Handle("POST /api/v1/group-requests/{id}/accept", user(g.acceptRequest))
	mux.Handle("POST /api/v1/group-requests/{id}/decline", user(g.declineRequest))
}

type memberJSON struct {
	UserID      int64     `json:"userId"`
	DisplayName string    `json:"displayName"`
	AvatarHue   int64     `json:"avatarHue"`
	Role        string    `json:"role"`
	JoinedAt    time.Time `json:"joinedAt"`
}

// groupJSON is a group as seen by the caller: role is the caller's own role.
type groupJSON struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Role        string       `json:"role"`
	MemberCount int64        `json:"memberCount"`
	CreatedAt   time.Time    `json:"createdAt"`
	JoinedAt    time.Time    `json:"joinedAt"`
	Members     []memberJSON `json:"members,omitempty"`
}

func toGroupJSON(s groups.Summary) groupJSON {
	return groupJSON{ID: s.ID, Name: s.Name, Role: s.Role, MemberCount: s.MemberCount, CreatedAt: s.CreatedAt, JoinedAt: s.JoinedAt}
}

func toGroupDetailJSON(d groups.Detail) groupJSON {
	out := toGroupJSON(d.Summary)
	out.Members = make([]memberJSON, 0, len(d.Members))
	for _, m := range d.Members {
		out.Members = append(out.Members, memberJSON{UserID: m.UserID, DisplayName: m.DisplayName, AvatarHue: m.AvatarHue, Role: m.Role, JoinedAt: m.JoinedAt})
	}
	return out
}

func (g *groupsAPI) fail(w http.ResponseWriter, r *http.Request, err error) {
	failRequest(g.log, w, r, err)
}

// writeGroup loads the group as the caller sees it and writes {"group": ...}.
func (g *groupsAPI) writeGroup(w http.ResponseWriter, r *http.Request, status int, userID, groupID int64) {
	d, err := g.groups.Get(r.Context(), userID, groupID)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	WriteJSON(w, status, map[string]any{"group": toGroupDetailJSON(d)})
}

func (g *groupsAPI) list(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	list, err := g.groups.List(r.Context(), p.UserID)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	out := make([]groupJSON, 0, len(list))
	for _, s := range list {
		out = append(out, toGroupJSON(s))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"groups": out})
}

func (g *groupsAPI) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	s, err := g.groups.Create(r.Context(), p.UserID, in.Name)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	g.writeGroup(w, r, http.StatusCreated, p.UserID, s.ID)
}

func (g *groupsAPI) get(w http.ResponseWriter, r *http.Request) {
	gid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	g.writeGroup(w, r, http.StatusOK, p.UserID, gid)
}

func (g *groupsAPI) rename(w http.ResponseWriter, r *http.Request) {
	gid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := g.groups.Rename(r.Context(), p.UserID, gid, in.Name); err != nil {
		g.fail(w, r, err)
		return
	}
	g.writeGroup(w, r, http.StatusOK, p.UserID, gid)
}

func (g *groupsAPI) delete(w http.ResponseWriter, r *http.Request) {
	gid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := g.groups.Delete(r.Context(), p.UserID, gid); err != nil {
		g.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *groupsAPI) requestMember(w http.ResponseWriter, r *http.Request) {
	gid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Username string `json:"username"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := g.groups.SendJoinRequest(r.Context(), p.UserID, gid, in.Username); err != nil {
		g.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
}

type joinRequestInviterJSON struct {
	UserID      int64  `json:"userId"`
	DisplayName string `json:"displayName"`
	AvatarHue   int64  `json:"avatarHue"`
}

type joinRequestJSON struct {
	ID        int64                  `json:"id"`
	GroupID   int64                  `json:"groupId"`
	GroupName string                 `json:"groupName"`
	InvitedBy joinRequestInviterJSON `json:"invitedBy"`
	CreatedAt time.Time              `json:"createdAt"`
}

func (g *groupsAPI) listRequests(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFrom(r.Context())
	list, err := g.groups.ListJoinRequests(r.Context(), p.UserID)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	out := make([]joinRequestJSON, 0, len(list))
	for _, req := range list {
		out = append(out, joinRequestJSON{
			ID:        req.ID,
			GroupID:   req.GroupID,
			GroupName: req.GroupName,
			InvitedBy: joinRequestInviterJSON{
				UserID:      req.InvitedBy.UserID,
				DisplayName: req.InvitedBy.DisplayName,
				AvatarHue:   req.InvitedBy.AvatarHue,
			},
			CreatedAt: req.CreatedAt,
		})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"requests": out})
}

func (g *groupsAPI) acceptRequest(w http.ResponseWriter, r *http.Request) {
	rid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	s, err := g.groups.AcceptJoinRequest(r.Context(), p.UserID, rid)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"group": toGroupJSON(s)})
}

func (g *groupsAPI) declineRequest(w http.ResponseWriter, r *http.Request) {
	rid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := g.groups.DeclineJoinRequest(r.Context(), p.UserID, rid); err != nil {
		g.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *groupsAPI) removeMember(w http.ResponseWriter, r *http.Request) {
	gid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	uid, ok := pathID(w, r, "userId")
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := g.groups.RemoveMember(r.Context(), p.UserID, gid, uid); err != nil {
		g.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *groupsAPI) transfer(w http.ResponseWriter, r *http.Request) {
	gid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		UserID int64 `json:"userId"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := g.groups.TransferOwnership(r.Context(), p.UserID, gid, in.UserID); err != nil {
		g.fail(w, r, err)
		return
	}
	g.writeGroup(w, r, http.StatusOK, p.UserID, gid)
}

type inviteJSON struct {
	ID        int64      `json:"id"`
	Status    string     `json:"status"`
	MaxUses   int64      `json:"maxUses"`
	UseCount  int64      `json:"useCount"`
	ExpiresAt time.Time  `json:"expiresAt"`
	RevokedAt *time.Time `json:"revokedAt"`
	CreatedAt time.Time  `json:"createdAt"`
	CreatedBy string     `json:"createdBy"`
	Kind      string     `json:"kind"`
	GroupID   *int64     `json:"groupId"`
	GroupName *string    `json:"groupName"`
}

func toInviteJSON(i invites.Invite) inviteJSON {
	out := inviteJSON{
		ID: i.ID, Status: i.Status, MaxUses: i.MaxUses, UseCount: i.UseCount,
		ExpiresAt: i.ExpiresAt, RevokedAt: i.RevokedAt, CreatedAt: i.CreatedAt, CreatedBy: i.CreatedBy,
		Kind: i.Kind, GroupID: i.GroupID,
	}
	if i.GroupName != "" {
		out.GroupName = &i.GroupName
	}
	return out
}

func toInvitesJSON(list []invites.Invite) []inviteJSON {
	out := make([]inviteJSON, 0, len(list))
	for _, i := range list {
		out = append(out, toInviteJSON(i))
	}
	return out
}

type createInviteBody struct {
	MaxUses        int `json:"maxUses"`
	ExpiresInHours int `json:"expiresInHours"`
}

func (g *groupsAPI) listInvites(w http.ResponseWriter, r *http.Request) {
	gid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	list, err := g.invites.ListGroupInvites(r.Context(), p.UserID, gid)
	if err != nil {
		g.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"invites": toInvitesJSON(list)})
}

func (g *groupsAPI) createInvite(w http.ResponseWriter, r *http.Request) {
	gid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in createInviteBody
	if !decode(w, r, &in) {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	c, err := g.invites.CreateGroupInvite(r.Context(), p.UserID, gid, invites.CreateInput{MaxUses: in.MaxUses, ExpiresInHours: in.ExpiresInHours})
	if err != nil {
		g.fail(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]any{"url": c.URL, "invite": toInviteJSON(c.Invite)})
}

func (g *groupsAPI) revokeInvite(w http.ResponseWriter, r *http.Request) {
	gid, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	iid, ok := pathID(w, r, "inviteId")
	if !ok {
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := g.invites.RevokeGroupInvite(r.Context(), p.UserID, gid, iid); err != nil {
		g.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
