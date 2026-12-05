package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"

	"activitypub/remote"

	"anahita-libs/data/entities"
	"anahita-libs/servicecalls"
)

// flagMaxObjects is how many of a Flag's addresses are read: a report
// names an account and a few of its posts, never a whole server's.
const flagMaxObjects = 20

// flagged is another server's report of somebody here, or of posts here: a
// Flag, sent by its own actor, as Mastodon and others send them when the
// person reporting chooses to tell this server (roadmap row 177). It opens
// a case, as a report from somebody here would, with the server as the
// reporter and its words.
//
// Each post here that it names is reported; the profile only when it names
// no post here, so that one report is one case for each thing, not one more
// for the profile every time. Addresses that are not this server's are
// ignored: what is on another server is that server's to decide.
//
// At most 20 an hour from one server (abuse-report-service counts them):
// past that a Flag is taken and dropped, and the log says so.
func (h *Handlers) flagged(ctx context.Context, from *remote.Actor, body []byte) error {
	if h.Reports == nil {
		return nil
	}
	var flag struct {
		Object  json.RawMessage `json:"object"`
		Content string          `json:"content"`
	}
	if err := json.Unmarshal(body, &flag); err != nil {
		return nil
	}

	targets := h.flaggedHere(addressesIn(flag.Object))
	if len(targets) == 0 {
		return nil
	}

	server := hostOf(from.ID)
	content := strings.TrimSpace(flag.Content)
	for _, target := range targets {
		_, err := h.Reports.AddServerReport(ctx, h.ReportsHost, servicecalls.ServerReport{
			TargetID: target.ID, Server: server, Content: content,
		})
		switch {
		case errors.Is(err, servicecalls.ErrTooMany):
			log.Printf("inbox: Flag from %s dropped: its 20 reports this hour are in", server)
			return nil
		case errors.Is(err, servicecalls.ErrNotFound):
			continue
		case err != nil:
			// Tried again by the sender: one server's report of one thing
			// is one report however often it arrives.
			return err
		}
	}
	return nil
}

// flaggedHere is what of a Flag's addresses is here: its posts, or, when it
// names none, the profile.
func (h *Handlers) flaggedHere(addresses []string) []*entities.AnahitaNode {
	if len(addresses) > flagMaxObjects {
		addresses = addresses[:flagMaxObjects]
	}
	var posts []*entities.AnahitaNode
	var profile *entities.AnahitaNode
	seen := map[int64]bool{}
	for _, address := range addresses {
		if address == "" || len(address) > 512 || !h.Site.IsOurs(address) {
			continue
		}
		if post := h.answeredHere(address); post != nil && !post.IsRemote() {
			if !seen[post.ID] {
				seen[post.ID] = true
				posts = append(posts, post)
			}
			continue
		}
		if profile == nil {
			profile = h.federating(h.personByUUID(h.addresses.UUIDOf(address)))
		}
	}
	if len(posts) > 0 {
		return posts
	}
	if profile != nil {
		return []*entities.AnahitaNode{profile}
	}
	return nil
}

// addressesIn reads an object that is one address, one thing with an id,
// or a list of either.
func addressesIn(raw json.RawMessage) []string {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		list = []json.RawMessage{raw}
	}
	addresses := make([]string, 0, len(list))
	for _, each := range list {
		var address string
		if json.Unmarshal(each, &address) != nil {
			var object struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(each, &object) != nil {
				continue
			}
			address = object.ID
		}
		if address != "" {
			addresses = append(addresses, address)
		}
	}
	return addresses
}
