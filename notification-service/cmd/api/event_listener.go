package main

import (
	"anahita-libs/event"
	"log"
	"notification/cmd/api/handlers"
	"notification/config"
)

func startEventListerner(h *handlers.Handlers, config *config.Config) error {
	// create amqp connection
	amqpConn, err := event.ConnectToAMQP(config)
	if err != nil {
		return err
	}

	cosumer, err := event.NewConsumer(amqpConn)
	if err != nil {
		return err
	}

	topics := []string{
		"node.medium.*.*.*.v1",
		"node.repost.*.*.*.v1",
		"edge.voteup.*.*.v1",
		"edge.follow.*.*.v1",
		// A post naming somebody here.
		"edge.mention.*.*.v1",
		// Somebody here in a picture or a video.
		"edge.tag.*.*.v1",
		"edge.follow-request.*.*.v1",
		"edge.invite.*.*.v1",
		// Events, the kind people go to.
		"event.*.*.v1",
		"edge.admin.*.*.v1",
		// A post put in a collection, and taken out.
		"edge.item.*.*.v1",
		// A post waiting to go in a collection, for its owner's approval.
		"edge.item-request.*.*.v1",
		// A block: the two are told nothing more of each other.
		"edge.block.*.added.v1",
		// A note kept from another server: a reply among them is news to
		// whoever here it answers. See anahita-libs/event/remote.go.
		event.RemoteMediaTopic,
		// A repost from another server taken back there.
		event.RemoteRepostTopic,
		// Somebody followed from here moved their account elsewhere.
		event.RemoteMovedTopic,
		// A post given a content warning by the administrators.
		event.EventMediumWarned,
		// A decision of the administrators that can be appealed (roadmap
		// row 158 of anahita-web).
		event.EventModerationDecided,
		// An appeal of one answered.
		event.EventAppealAnswered,
		// A group's admins removed what somebody wrote in it (row 158,
		// item 9).
		event.EventGroupPostRemoved,
		// A profile's verified domain lapsed (roadmap row 63 of anahita-web).
		event.EventDomainLapsed,
		// An import from Bluesky ended, for whoever asked for it.
		event.EventBlueskyFollowersImported,
		event.EventBlueskyFollowsImported,
		// Somebody mentioned in a chat of several, and the chat read or
		// left (message-service).
		event.EventChatMentioned,
		event.EventChatRead,
		event.EventChatLeft,
	}
	if err = cosumer.Listen(topics, h.Event.HandleEvents); err != nil {
		return err
	}

	log.Println("Event listener started successfully.")

	return nil
}
