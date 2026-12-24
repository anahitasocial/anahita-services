package services

import (
	"context"
	"errors"
	"time"

	"anahita-libs/servicecalls"
)

// AppealsInterface hands abuse-report-service an appeal made at sign-in
// (anahita-web row 158): by somebody whose account an administrator
// disabled or deleted, who cannot sign in to appeal as others do.
type AppealsInterface interface {
	// Add files the appeal; servicecalls.ErrAppealed, ErrClosed or
	// ErrNotFound when it was not.
	Add(personID, logID int64, text string) (int64, error)
}

type appeals struct {
	client *servicecalls.Client
	host   string
}

// NewAppeals calls abuse-report-service at host, on the internal port.
func NewAppeals(host string) (AppealsInterface, error) {
	client, err := servicecalls.NewClient(10 * time.Second)
	if err != nil {
		return nil, err
	}
	return &appeals{client: client, host: host}, nil
}

func (a *appeals) Add(personID, logID int64, text string) (int64, error) {
	if a == nil || a.client == nil {
		return 0, errors.New("appeals: no client")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return a.client.AddAppeal(ctx, a.host, servicecalls.Appeal{LogID: logID, PersonID: personID, Text: text})
}
