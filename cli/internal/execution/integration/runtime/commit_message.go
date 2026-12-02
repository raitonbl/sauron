package runtime

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// What the template of the commits' message may name: .Execution.Name, .Execution.ID, .Feature.Name, .Scenario.Name
// and .Collection. Nothing a scenario is given: a commit's message stays in the repository's history.
type CommitMessageData struct {
	ExecutionName, ExecutionID string
	Collection, Feature        string
	Scenario                   string
}

// Renders text, written as a dynamic value is and refused as one is, with d. A control character in d's fields is
// written as a space, so a name cannot add lines, such as a trailer, to the message.
func CommitMessage(text string, d CommitMessageData) (string, error) {
	t, err := templateOf(text)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, map[string]any{
		"Execution":  map[string]any{"Name": withoutControls(d.ExecutionName), "ID": withoutControls(d.ExecutionID)},
		"Feature":    map[string]any{"Name": withoutControls(d.Feature)},
		"Scenario":   map[string]any{"Name": withoutControls(d.Scenario)},
		"Collection": withoutControls(d.Collection),
	}); err != nil {
		return "", fmt.Errorf("%w %q: %w", errTemplate, text, withoutTemplatePosition(err))
	}
	return b.String(), nil
}

// A config.Requirement: the template renders, so a field it may not name fails when the configuration loads rather
// than at the first commit.
func CommitMessageRenders(cfg config.Configuration) error {
	text := cfg.Repository.CommitMessage
	if strings.TrimSpace(text) == "" {
		return errors.New("repository.commit_message: is empty")
	}
	if _, err := CommitMessage(text, CommitMessageData{}); err != nil {
		return fmt.Errorf("repository.commit_message: %w", err)
	}
	return nil
}

func withoutControls(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
