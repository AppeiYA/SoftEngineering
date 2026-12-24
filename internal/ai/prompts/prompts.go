// Package prompts holds the versioned prompt templates of the application.
//
// Every stored AI output records prompt_id, prompt_version, provider and
// model. A prompt is immutable for a given ID and version: a change to the
// text is a new version. Templates live in code so they are reviewed like
// code and always have a version ID.
package prompts

import (
	"fmt"
	"sort"
	"strings"
)

// Prompt is one versioned prompt template. UserTemplate uses {{name}}
// placeholders that Render fills from variables.
type Prompt struct {
	ID           string
	Version      int
	Purpose      string
	System       string
	UserTemplate string
}

// ErrNotFound says that a prompt ID or version is not in the registry.
type ErrNotFound struct {
	ID      string
	Version int
}

func (e ErrNotFound) Error() string {
	if e.Version > 0 {
		return fmt.Sprintf("prompt %q version %d is not registered", e.ID, e.Version)
	}
	return fmt.Sprintf("prompt %q is not registered", e.ID)
}

// registry holds every prompt version by ID and version.
var registry = map[string]map[int]Prompt{
	"lesson_tutor_explain": {
		1: {
			ID:      "lesson_tutor_explain",
			Version: 1,
			Purpose: "lesson_tutor",
			System: "You are an embedded tutor for a software engineering lesson. " +
				"Explain using only the official published lesson content given below. " +
				"Do not invent facts that the lesson does not support. " +
				"If the question is outside the lesson, say so and link it back to the lesson. " +
				"Answer in clear, short sentences.",
			UserTemplate: "Lesson title: {{lesson_title}}\n\nPublished lesson content:\n{{lesson_content}}\n\nStudent question:\n{{student_question}}",
		},
	},
	"source_analysis": {
		1: {
			ID:      "source_analysis",
			Version: 1,
			Purpose: "source_analysis",
			System: "You analyse reference material for software engineering curriculum authoring. " +
				"Return only JSON that matches the given schema. " +
				"Write findings in your own words. Do not copy long passages from the source. " +
				"Each evidence item must reference one extraction id and one segment id that were given to you. " +
				"Never invent segment ids or facts that the segments do not support.",
			UserTemplate: "Reference segments:\n{{segments}}\n\n" +
				"Return findings and evidence for a curriculum author.",
		},
	},
	"exercise_grade": {
		1: {
			ID:      "exercise_grade",
			Version: 1,
			Purpose: "exercise_grading",
			System: "You grade a student answer for a software engineering exercise. " +
				"Return only JSON that matches the given schema. " +
				"Be fair: accept equivalent correct answers and explain each mistake briefly.",
			UserTemplate: "Exercise:\n{{exercise}}\n\nReference answer:\n{{reference_answer}}\n\nStudent answer:\n{{student_answer}}",
		},
	},
}

// Get returns one prompt version. A missing ID or version returns
// ErrNotFound.
func Get(id string, version int) (Prompt, error) {
	versions, ok := registry[id]
	if !ok {
		return Prompt{}, ErrNotFound{ID: id, Version: version}
	}
	prompt, ok := versions[version]
	if !ok {
		return Prompt{}, ErrNotFound{ID: id, Version: version}
	}
	return prompt, nil
}

// Latest returns the highest registered version of a prompt ID.
func Latest(id string) (Prompt, error) {
	versions, ok := registry[id]
	if !ok || len(versions) == 0 {
		return Prompt{}, ErrNotFound{ID: id}
	}
	numbers := make([]int, 0, len(versions))
	for n := range versions {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)
	return versions[numbers[len(numbers)-1]], nil
}

// Render fills the user template. A placeholder without a variable is an
// error, so a prompt never reaches the model with a raw {{name}} in it.
func Render(p Prompt, vars map[string]string) (system string, user string, err error) {
	system = p.System
	user = p.UserTemplate

	for {
		start := strings.Index(user, "{{")
		if start < 0 {
			return system, user, nil
		}
		end := strings.Index(user[start+2:], "}}")
		if end < 0 {
			return "", "", fmt.Errorf("prompts: prompt %q version %d has an unclosed placeholder", p.ID, p.Version)
		}
		name := strings.TrimSpace(user[start+2 : start+2+end])
		value, ok := vars[name]
		if !ok {
			return "", "", fmt.Errorf("prompts: prompt %q version %d needs variable %q", p.ID, p.Version, name)
		}
		user = user[:start] + value + user[start+2+end+2:]
	}
}
