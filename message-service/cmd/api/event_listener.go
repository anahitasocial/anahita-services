package main

import (
	"log"

	"anahita-libs/event"
	"message/cmd/api/handlers"
	"message/config"
)

// listen hears a person purged (handlers.EventsHandler).
func listen(h *handlers.Handlers, config *config.Config) error {
	conn, err := event.ConnectToAMQP(config)
	if err != nil {
		return err
	}
	consumer, err := event.NewConsumer(conn)
	if err != nil {
		return err
	}
	if err := consumer.Listen([]string{handlers.PurgedTopic, handlers.RemotePurgedTopic}, h.Events.Handle); err != nil {
		return err
	}
	log.Println("Event listener started successfully.")
	return nil
}
