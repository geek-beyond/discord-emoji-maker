package discord

import (
	"context"
	"encoding/json"
	"errors"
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
			Status  string `json:"status"`
			Outcome string `json:"buildOutcome"`
			Trigger struct {
				Branch string `json:"branch"`
				Repo   string `json:"repoName"`
				Owner  string `json:"providerAccountName"`
			} `json:"buildTriggerMetadata"`
		} `json:"payload"`
	}
	if json.Unmarshal(body, &event) != nil {
		return errors.New("invalid build event")
	}
	switch {
	case event.Type == "cf.workersBuilds.worker.build.succeeded" &&
		event.Source.Type == "workersBuilds.worker" &&
		event.Source.WorkerName == "discord-emoji-maker" &&
		event.Payload.Status == "success" &&
		event.Payload.Outcome == "success" &&
		event.Payload.Trigger.Branch == "main" &&
		event.Payload.Trigger.Repo == "discord-emoji-maker" &&
		event.Payload.Trigger.Owner == "geek-beyond":
		return d.SyncCommands(ctx, applicationID)
	default:
		return nil
	}
}
