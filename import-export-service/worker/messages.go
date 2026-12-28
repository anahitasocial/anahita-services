package worker

import (
	"context"
	"time"

	"anahita-libs/data/entities"
	"anahita-libs/data/services"
	"anahita-libs/servicecalls"

	"importexport/archive"
)

// MessageService is the name a server switches messages off by, in
// instance.json.
const MessageService = "message-service"

// MessageSource reads a person's chats from message-service, on
// its internal port (anahita-web row 123), and who and what is in them
// through the graph, as the person may see them.
type MessageSource struct {
	Calls *servicecalls.Client
	Host  string
	// What the server offers: no messages, no chats to read.
	Instance services.GraphGRPCInterface
	Graph    services.GraphNodeGRPCInterface
}

func (m *MessageSource) context() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), time.Minute)
}

// Chats is a page of the chats a person is in; none on a
// server whose instance.json switches message-service off.
func (m *MessageSource) Chats(personID int64, offset uint64) ([]servicecalls.Chat, error) {
	if offset == 0 {
		offered, err := m.Instance.ReadInstance()
		if err != nil {
			return nil, err
		}
		if !offered.OffersService(MessageService) {
			return nil, nil
		}
	}
	ctx, cancel := m.context()
	defer cancel()
	return m.Calls.Chats(ctx, m.Host, personID, offset, archive.PageSize)
}

func (m *MessageSource) ChatMessages(personID, chatID, afterID int64) ([]servicecalls.ExcerptMessage, error) {
	ctx, cancel := m.context()
	defer cancel()
	return m.Calls.ChatMessages(ctx, m.Host, personID, chatID, afterID, archive.PageSize)
}

func (m *MessageSource) ChatPhoto(personID, chatID, photoID int64) ([]byte, string, error) {
	ctx, cancel := m.context()
	defer cancel()
	return m.Calls.ChatPhoto(ctx, m.Host, personID, chatID, photoID)
}

func (m *MessageSource) ChatVoiceNote(personID, chatID, voiceNoteID int64) ([]byte, string, error) {
	ctx, cancel := m.context()
	defer cancel()
	return m.Calls.ChatVoiceNote(ctx, m.Host, personID, chatID, voiceNoteID)
}

func (m *MessageSource) Nodes(personID int64, ids []int64) (map[int64]*entities.AnahitaNode, error) {
	nodes, err := m.Graph.BatchRead(&services.GraphNodeBatchReadRequest{IDs: ids, Viewer: as(personID), AccessCheck: true})
	if err != nil {
		return nil, err
	}
	found := make(map[int64]*entities.AnahitaNode, len(nodes))
	for _, node := range nodes {
		found[node.ID] = node
	}
	return found, nil
}
