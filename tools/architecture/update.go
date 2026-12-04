package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
)

type runner func(string, ...string) ([]byte, error)

func command(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

func updateDiagram(path, repository, eventPath string, run runner) error {
	if path != "docs/architecture.md" {
		return errors.New("automatic updates only support docs/architecture.md")
	}
	event, err := readPullRequestEvent(eventPath, repository)
	if err != nil {
		return err
	}
	head := event.PullRequest.Head
	if err := verifyCheckout(head.SHA, run); err != nil {
		return err
	}
	changed, err := diagramChanged(path, run)
	if err != nil {
		return err
	}
	if !changed {
		log.Print("architecture diagram is unchanged")
		return nil
	}
	current, err := run("gh", "api", fmt.Sprintf("repos/%s/pulls/%d", repository, event.Number), "--jq", ".head.sha")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(current)) != head.SHA {
		log.Print("pull request changed during generation; skipping update")
		return nil
	}
	return commitDiagram(path, repository, head.Ref, run)
}

type pullRequestEvent struct {
	Number      int `json:"number"`
	PullRequest struct {
		Head struct {
			SHA  string `json:"sha"`
			Ref  string `json:"ref"`
			Repo struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
	} `json:"pull_request"`
}

func readPullRequestEvent(eventPath, repository string) (pullRequestEvent, error) {
	var event pullRequestEvent
	data, err := os.ReadFile(eventPath)
	if err != nil {
		return event, err
	}
	if err := json.Unmarshal(data, &event); err != nil {
		return event, err
	}
	head := event.PullRequest.Head
	if repository == "" || event.Number == 0 || head.SHA == "" || head.Ref == "" || head.Repo.FullName != repository {
		return event, errors.New("automatic updates require a pull request from the same repository")
	}
	return event, nil
}

func verifyCheckout(expectedSHA string, run runner) error {
	sha, err := run("git", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(sha)) != expectedSHA {
		return errors.New("checkout does not match the pull request head")
	}
	return nil
}

func diagramChanged(path string, run runner) (bool, error) {
	// A missing file in HEAD also needs to be committed.
	if _, err := run("git", "rev-parse", "--verify", "HEAD:"+path); err != nil {
		return true, nil
	}
	if _, err := run("git", "diff", "--exit-code", "HEAD", "--", path); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

func commitDiagram(path, repository, ref string, run runner) error {
	steps := []struct {
		name string
		args []string
	}{
		{"git", []string{"add", "--", path}},
		{"git", []string{"-c", "user.name=github-actions[bot]", "-c", "user.email=41898282+github-actions[bot]@users.noreply.github.com", "commit", "--only", "-m", "docs: update generated Cloudflare architecture", "--", path}},
		// Authentication uses GH_TOKEN through gh; no credentials are persisted.
		// A normal push rejects concurrent updates instead of overwriting them.
		{"git", []string{"-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential", "push", "origin", "HEAD:refs/heads/" + ref}},
		// GITHUB_TOKEN commits do not trigger push/pull_request workflows.
		{"gh", []string{"workflow", "run", "ci.yml", "--repo", repository, "--ref", ref}},
	}
	for _, step := range steps {
		if _, err := run(step.name, step.args...); err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
	}
	return nil
}
