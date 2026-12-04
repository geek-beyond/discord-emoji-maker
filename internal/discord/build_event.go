package discord

import (
	"context"
	"encoding/json"
	"errors"
	"log"
)

// SyncBuildEvent ignores events outside the production Workers Builds pipeline.
func (d Client) SyncBuildEvent(ctx context.Context, body []byte, applicationID string) error {
	var event struct {
		Type   string `json:"type"`
		Source struct {
			Type       string `json:"type"`
			WorkerName string `json:"workerName"`
		} `json:"source"`
		Payload struct {
			Trigger struct {
				Branch string `json:"branch"`
			} `json:"buildTriggerMetadata"`
		} `json:"payload"`
	}
	if json.Unmarshal(body, &event) != nil {
		return errors.New("invalid build event")
	}
	if event.Type == "cf.workersBuilds.worker.build.succeeded" &&
		event.Source.Type == "workersBuilds.worker" &&
		event.Source.WorkerName == "discord-emoji-maker" &&
		event.Payload.Trigger.Branch == "main" {
		return d.SyncCommands(ctx, applicationID)
	}
	log.Printf("command synchronization skipped: type=%q source=%q worker=%q branch=%q", event.Type, event.Source.Type, event.Source.WorkerName, event.Payload.Trigger.Branch)
	return nil
}
