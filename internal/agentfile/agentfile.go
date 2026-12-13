// Package agentfile reads and writes Markdown files for agent skills and memories.
package agentfile

import (
	"fmt"
	"regexp"
	"strings"
)

type Skill struct {
	Name, When, Key string
	Steps           []string
	Notes           string
}

type Memory struct {
	Title, Key, Body string
}

func parseHeader(data []byte, fields map[string]*string) (string, error) {
	text, ok := strings.CutPrefix(strings.ReplaceAll(string(data), "\r\n", "\n"), "---\n")
	header, body, closed := strings.Cut(text, "\n---\n")
	if !ok || !closed {
		return "", fmt.Errorf("expected front matter between --- lines")
	}
	for line := range strings.SplitSeq(header, "\n") {
		key, value, ok := strings.Cut(line, ":")
		dest := fields[key]
		value = strings.TrimSpace(value)
		if !ok || dest == nil || *dest != "" || value == "" {
			return "", fmt.Errorf("invalid or repeated front matter field %q", key)
		}
		*dest = value
	}
	return strings.TrimSpace(body), nil
}

func ParseMemory(data []byte) (Memory, error) {
	var m Memory
	body, err := parseHeader(data, map[string]*string{"title": &m.Title, "key": &m.Key})
	if err != nil {
		return Memory{}, err
	}
	if m.Title == "" || body == "" {
		return Memory{}, fmt.Errorf("a memory needs a title and body")
	}
	m.Body = body
	return m, nil
}

func ParseKnowledgeText(data []byte, stem string) (Memory, string, error) {
	var m Memory
	var audience string
	body, err := parseHeader(data, map[string]*string{"title": &m.Title, "key": &m.Key, "audience": &audience})
	if err != nil {
		return Memory{}, "", err
	}
	if m.Title == "" && audience != "" {
		m.Title = stem
	}
	if m.Title == "" || body == "" {
		return Memory{}, "", fmt.Errorf("a knowledge text needs a title and body")
	}
	m.Body = body
	return m, audience, nil
}

var stepPrefix = regexp.MustCompile(`^[0-9]+\.[ \t]+`)

func ParseSkill(data []byte) (Skill, error) {
	var s Skill
	body, err := parseHeader(data, map[string]*string{"name": &s.Name, "when": &s.When, "key": &s.Key})
	if err != nil {
		return Skill{}, err
	}
	if s.Name == "" || s.When == "" {
		return Skill{}, fmt.Errorf("a skill needs name and when fields")
	}

	var step strings.Builder
	for body != "" {
		line, rest, _ := strings.Cut(body, "\n")
		body = rest
		if line == "## Notes" {
			s.Notes = strings.TrimSpace(rest)
			break
		}
		if prefix := stepPrefix.FindString(line); prefix != "" {
			if step.Len() > 0 {
				s.Steps = append(s.Steps, strings.TrimSpace(step.String()))
				step.Reset()
			}
			content := strings.TrimSpace(line[len(prefix):])
			if content == "" {
				return Skill{}, fmt.Errorf("empty step %d", len(s.Steps)+1)
			}
			step.WriteString(content)
		} else if step.Len() > 0 && (line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			step.WriteByte('\n')
			step.WriteString(strings.TrimPrefix(line, "   "))
		} else {
			return Skill{}, fmt.Errorf("expected a numbered skill step")
		}
	}
	if step.Len() == 0 {
		return Skill{}, fmt.Errorf("a skill needs numbered steps")
	}
	s.Steps = append(s.Steps, strings.TrimSpace(step.String()))
	return s, nil
}

func WriteMemory(m Memory) ([]byte, error) {
	return WriteKnowledgeText(m, "")
}

func WriteKnowledgeText(m Memory, audience string) ([]byte, error) {
	if strings.TrimSpace(m.Title) == "" || strings.TrimSpace(m.Body) == "" || strings.ContainsAny(m.Title+m.Key+audience, "\r\n") {
		return nil, fmt.Errorf("a memory needs a title and body with single-line front matter fields")
	}
	var out strings.Builder
	fmt.Fprintf(&out, "---\ntitle: %s\n", m.Title)
	if m.Key != "" {
		fmt.Fprintf(&out, "key: %s\n", m.Key)
	}
	if audience != "" {
		fmt.Fprintf(&out, "audience: %s\n", audience)
	}
	fmt.Fprintf(&out, "---\n\n%s\n", m.Body)
	return []byte(out.String()), nil
}

func WriteSkill(s Skill) ([]byte, error) {
	if strings.TrimSpace(s.Name) == "" || strings.TrimSpace(s.When) == "" || strings.ContainsAny(s.Name+s.When+s.Key, "\r\n") || len(s.Steps) == 0 {
		return nil, fmt.Errorf("a skill needs single-line front matter fields, name, when and numbered steps")
	}
	var out strings.Builder
	fmt.Fprintf(&out, "---\nname: %s\nwhen: %s\n", s.Name, s.When)
	if s.Key != "" {
		fmt.Fprintf(&out, "key: %s\n", s.Key)
	}
	out.WriteString("---\n\n")
	for i, step := range s.Steps {
		if strings.TrimSpace(step) == "" {
			return nil, fmt.Errorf("empty step %d", i+1)
		}
		fmt.Fprintf(&out, "%d. %s\n", i+1, strings.ReplaceAll(step, "\n", "\n   "))
	}
	if s.Notes != "" {
		fmt.Fprintf(&out, "\n## Notes\n%s\n", s.Notes)
	}
	return []byte(out.String()), nil
}
