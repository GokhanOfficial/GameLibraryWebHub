// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import "context"

// VisibleOwner is the public identity of a visible owner in a library scope.
type VisibleOwner struct {
	UserID      int64  `json:"userId"`
	DisplayName string `json:"displayName"`
	AvatarHue   int64  `json:"avatarHue"`
}

// Ownership reports the viewer's ownership and the scope's visible owners.
// A viewer who hid a game still owns it.
type Ownership struct {
	OwnedByMe bool
	Owners    []VisibleOwner
}

// OwnershipByGame checks scope access and loads ownership for the requested
// games using the same rows and aggregation as the library.
func (s *Service) OwnershipByGame(ctx context.Context, userID int64, sc Scope, gameIDs map[int64]struct{}) (map[int64]Ownership, error) {
	out := make(map[int64]Ownership, len(gameIDs))
	if len(gameIDs) == 0 {
		_, err := s.loadScopeMeta(ctx, userID, sc)
		return out, err
	}
	d, err := s.loadRows(ctx, userID, sc)
	if err != nil {
		return nil, err
	}
	requested := d.rows[:0]
	for _, row := range d.rows {
		if _, ok := gameIDs[row.game]; ok {
			requested = append(requested, row)
		}
	}
	for id, a := range aggregate(requested, userID) {
		own := Ownership{OwnedByMe: len(a.mine) > 0}
		for _, m := range d.members {
			if _, visible := a.owners[m.ID]; visible {
				own.Owners = append(own.Owners, VisibleOwner{UserID: m.ID, DisplayName: m.DisplayName, AvatarHue: m.AvatarHue})
			}
		}
		out[id] = own
	}
	return out, nil
}
