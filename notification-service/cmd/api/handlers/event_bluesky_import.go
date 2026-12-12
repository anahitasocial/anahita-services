package handlers

import (
	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"notification/data/entities"
)

// An import from Bluesky ended, which its asker waited minutes for and may
// have left the page of: a connected account's followers there now follow
// here, or the accounts it follows there are followed here.
const (
	NotificationTypeBlueskyFollowersImported = "bluesky_followers_imported"
	NotificationTypeBlueskyFollowsImported   = "bluesky_follows_imported"
)

// eventBlueskyImported tells whoever asked for the import, the person or
// the channel's admin who did, that it ended. The profile is the subject
// and the target. No choice turns it off: it was asked for.
func (h *eventHandler) eventBlueskyImported(payload *event.EventPayload) error {
	if payload.ViewerID <= 0 {
		return nil
	}
	profile, err := h.Srv.ActorsGRPC.Read(payload.TargetID, an_entities.NewViewer())
	if err != nil {
		return err
	}
	if profile == nil || profile.ID == 0 || profile.IsRemote() {
		return nil
	}

	n := entities.NewNotification()
	n.Type = NotificationTypeBlueskyFollowersImported
	if payload.Name == event.EventBlueskyFollowsImported {
		n.Type = NotificationTypeBlueskyFollowsImported
	}
	n.Service = payload.SourceService
	n.Subject.ID = profile.ID
	n.Subject.Type = profile.Type
	n.Target.ID = profile.ID
	n.Target.Type = profile.Type
	n.RecipientID = payload.ViewerID
	if err := n.Validate(); err != nil {
		return err
	}
	_, err = h.add(n)
	return err
}
