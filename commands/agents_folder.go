package commands

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/copera/copera-cli/internal/agentfile"
	"github.com/copera/copera-cli/internal/api"
)

const agentLinkFile = ".copera/agent.json"

type agentLink struct {
	Workspace string            `json:"workspaceId"`
	InstallID string            `json:"installId"`
	Files     map[string]string `json:"files"`
}

func (link agentLink) save(root *os.Root) error {
	data, err := json.MarshalIndent(link, "", "  ")
	if err != nil {
		return err
	}
	return writeDesignFile(root, agentLinkFile, append(data, '\n'))
}

type agentManifest struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Name          string                `json:"name"`
	Bot           *api.AgentAvatar      `json:"bot,omitempty"`
	Description   *string               `json:"description,omitempty"`
	RoleLine      *string               `json:"roleLine,omitempty"`
	Audience      string                `json:"audience,omitempty"`
	Traits        []api.AgentTraitInput `json:"traits,omitempty"`
	Settings      agentFolderSettings   `json:"settings"`
	Members       []agentFolderMember   `json:"members,omitempty"`
	Knowledge     struct {
		Audience string            `json:"audience,omitempty"`
		Links    []agentFolderLink `json:"links,omitempty"`
	} `json:"knowledge"`
	Computers     []string `json:"computers,omitempty"`
	Omni          []string `json:"omni,omitempty"`
	SecretsNeeded []string `json:"secretsNeeded"`
}

type agentFolderMember struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type agentFolderLink struct {
	Key      string   `json:"key,omitempty"`
	Kind     string   `json:"kind"`
	Audience string   `json:"audience,omitempty"`
	ID       string   `json:"id,omitempty"`
	URL      string   `json:"url,omitempty"`
	Subpages bool     `json:"subpages,omitempty"`
	TableIDs []string `json:"tableIds,omitempty"`
	ViewID   string   `json:"viewId,omitempty"`
}

type agentFolderSettings struct {
	Model        *api.AgentModel              `json:"model,omitempty"`
	Speed        string                       `json:"speed,omitempty"`
	Budget       *agentFolderBudget           `json:"budget,omitempty"`
	Brain        *api.AgentBrainSettingsPatch `json:"brain,omitempty"`
	WorkingHours *agentFolderHours            `json:"workingHours,omitempty"`
	Access       map[string]bool              `json:"access,omitempty"`
}

type agentFolderBudget struct {
	Weekly  string `json:"weekly"`
	OnLimit string `json:"onLimit"`
}

type agentFolderHours struct {
	Days []string `json:"days"`
	From string   `json:"from"`
	To   string   `json:"to"`
}

type agentFolder struct {
	manifest     agentManifest
	files        map[string]string
	instructions string
	skills       map[string]agentfile.Skill
	memories     map[string]agentfile.Memory
	knowledge    []agentFolderSource
	routines     map[string]api.AgentRoutineInput
}

type agentFolderSource struct {
	file, audience string
	api.AgentKnowledgeItem
}

func readAgentFolder(root *os.Root) (*agentFolder, error) {
	f := &agentFolder{files: map[string]string{}, skills: map[string]agentfile.Skill{}, memories: map[string]agentfile.Memory{}, routines: map[string]api.AgentRoutineInput{}}
	read := func(name string) ([]byte, error) {
		data, err := readDesignFile(root, name)
		if err == nil {
			f.files[name] = sha256Hex(data)
		}
		return data, err
	}
	data, err := read("agent.json")
	if err != nil {
		return nil, err
	}
	m := &f.manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(m); err != nil {
		return nil, fmt.Errorf("agent.json: %w", err)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return nil, fmt.Errorf("agent.json: expected a single JSON object")
	}
	if m.SchemaVersion != 1 || strings.TrimSpace(m.Name) == "" {
		return nil, fmt.Errorf("agent.json: schemaVersion 1 and name are required")
	}
	if m.Settings.Speed != "" && m.Settings.Speed != "standard" && m.Settings.Speed != "ultra-fast" {
		return nil, fmt.Errorf("agent.json: speed must be standard or ultra-fast")
	}
	m.Knowledge.Audience = cmp.Or(m.Knowledge.Audience, "team")
	if m.Knowledge.Audience != "team" && m.Knowledge.Audience != "customers" {
		return nil, fmt.Errorf("agent.json: knowledge.audience must be team or customers")
	}
	for _, link := range m.Knowledge.Links {
		item := api.AgentKnowledgeItem{Key: link.Key, Kind: link.Kind}
		switch link.Kind {
		case "doc":
			item.DocumentID = link.ID
		case "drive_file":
			item.DriveContentID = link.ID
		case "board":
			item.BoardID, item.TableIDs, item.ViewID = link.ID, link.TableIDs, link.ViewID
		case "url":
			item.URL = link.URL
		default:
			return nil, fmt.Errorf("agent.json: invalid knowledge link kind %q", link.Kind)
		}
		f.knowledge = append(f.knowledge, agentFolderSource{"agent.json", link.Audience, item})
	}
	if data, err := read("instructions.md"); err == nil {
		f.instructions = string(data)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if data, err := read("knowledge/facts.md"); err == nil {
		if err := f.readFacts(data); err != nil {
			return nil, fmt.Errorf("knowledge/facts.md: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, dir := range []string{"skills", "memory", "knowledge/texts", "routines"} {
		ext := ".md"
		if dir == "routines" {
			ext = ".json"
		}
		entries, err := fs.ReadDir(root.FS(), dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			stem, ok := strings.CutSuffix(entry.Name(), ext)
			if !ok || entry.IsDir() {
				continue
			}
			name := dir + "/" + entry.Name()
			data, err := read(name)
			if err != nil {
				return nil, err
			}
			switch dir {
			case "skills":
				s, err := agentfile.ParseSkill(data)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				s.Key = cmp.Or(s.Key, stem)
				f.skills[name] = s
			case "memory":
				m, err := agentfile.ParseMemory(data)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				m.Key = cmp.Or(m.Key, stem)
				f.memories[name] = m
			case "knowledge/texts":
				item := api.AgentKnowledgeItem{Kind: "text", Title: stem, Key: stem, Text: string(data)}
				var audience string
				if bytes.HasPrefix(data, []byte("---\n")) || bytes.HasPrefix(data, []byte("---\r\n")) {
					text, override, err := agentfile.ParseKnowledgeText(data, stem)
					if err != nil {
						return nil, fmt.Errorf("%s: %w", name, err)
					}
					audience = override
					item.Title, item.Key, item.Text = text.Title, cmp.Or(text.Key, stem), text.Body
				}
				f.knowledge = append(f.knowledge, agentFolderSource{name, audience, item})
			case "routines":
				var routine api.AgentRoutineInput
				if err := json.Unmarshal(data, &routine); err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				if routine.Name == "" || routine.Goal == "" || routine.ScheduleKind == "" {
					return nil, fmt.Errorf("%s: a routine needs name, goal and scheduleKind", name)
				}
				f.routines[name] = routine
			}
		}
	}
	for i := range f.knowledge {
		source := &f.knowledge[i]
		source.audience = cmp.Or(source.audience, m.Knowledge.Audience)
		if source.audience != "team" && source.audience != "customers" {
			return nil, fmt.Errorf("%s: audience must be team or customers", source.file)
		}
	}
	return f, nil
}

func (f *agentFolder) readFacts(data []byte) error {
	text := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	if text == "" {
		return nil
	}
	if !strings.HasPrefix(text, "## ") {
		return fmt.Errorf("expected a ## heading")
	}
	for block := range strings.SplitSeq(text[3:], "\n## ") {
		title, body, _ := strings.Cut(block, "\n")
		item := api.AgentKnowledgeItem{Kind: "fact", Title: strings.TrimSpace(title)}
		var audience string
		body = strings.TrimSpace(body)
		if meta, ok := strings.CutPrefix(body, "---\n"); ok {
			header, rest, closed := strings.Cut(meta, "\n---\n")
			if !closed {
				return fmt.Errorf("missing closing --- for %q", title)
			}
			body = rest
			for line := range strings.SplitSeq(header, "\n") {
				field, value, _ := strings.Cut(line, ":")
				value = strings.TrimSpace(value)
				switch field {
				case "key":
					item.Key = value
				case "audience":
					audience = value
				case "pinned":
					if value != "true" && value != "false" {
						return fmt.Errorf("invalid pinned value %q", value)
					}
					item.Pinned = new(value == "true")
				default:
					return fmt.Errorf("invalid fact field %q", field)
				}
			}
		}
		item.Text = strings.TrimSpace(strings.ReplaceAll("\n"+body, "\n\\## ", "\n## "))
		if item.Title == "" || item.Text == "" {
			return fmt.Errorf("a fact needs a title and body")
		}
		if item.Key == "" {
			item.Key = agentFileStem(item.Title)
		}
		f.knowledge = append(f.knowledge, agentFolderSource{"knowledge/facts.md", audience, item})
	}
	return nil
}

func agentFileStem(title string) string {
	parts := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') })
	key := strings.Join(parts, "-")
	if key == "" || len(key) > 80 {
		return sha256Hex([]byte(title))[:16]
	}
	return key
}
