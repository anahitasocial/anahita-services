package handlers

import (
	an_entities "anahita-libs/data/entities"
	"anahita-libs/event"
	"notification/data/entities"
)

// NotificationTypeDomainLapsed tells a profile's owner that its verified
// domain lapsed, its record gone a week (roadmap row 63 of anahita-web): the
// mark is off until the record is found again.
const NotificationTypeDomainLapsed = "domain_lapsed"

// eventDomainLapsed tells a person, or a group's or a channel's admins, that
// its domain lapsed. The profile is the subject and the target: nobody did
// it. No choice turns it off.
func (h *eventHandler) eventDomainLapsed(payload *event.EventPayload) error {
	profile, err := h.Srv.ActorsGRPC.Read(payload.TargetID, an_entities.NewViewer())
	if err != nil {
		return err
	}
	if profile == nil || profile.ID == 0 || profile.IsRemote() {
		return nil
	}

	recipients := []int64{profile.ID}
	if !profile.IsPerson() {
		admins, err := h.Srv.ActorAdminsGRPC.Browse(profile.ID)
		if err != nil {
			return err
		}
		recipients = recipients[:0]
		for _, admin := range admins {
			if admin != nil && admin.ID > 0 {
				recipients = append(recipients, admin.ID)
			}
		}
	}

	for _, recipient := range recipients {
		n := entities.NewNotification()
		n.Type = NotificationTypeDomainLapsed
		n.Service = payload.SourceService
		n.Subject.ID = profile.ID
		n.Subject.Type = profile.Type
		n.Target.ID = profile.ID
		n.Target.Type = profile.Type
		n.RecipientID = recipient
		if err := n.Validate(); err != nil {
			return err
		}
		if _, err := h.add(n); err != nil {
			return err
		}
	}
	return nil
}
