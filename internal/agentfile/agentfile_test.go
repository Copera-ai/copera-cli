package agentfile

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSkill(t *testing.T) {
	const markdown = `---
name: Follow up
when: At 10:00
key: follow-up
---

1. Check leads
   in the inbox
2. Write a reply

## Notes
Short replies.
No offers.
`

	for _, tc := range []struct {
		name, file string
		want       Skill
	}{
		{"steps and notes", markdown, Skill{
			Name: "Follow up", When: "At 10:00", Key: "follow-up",
			Steps: []string{"Check leads\nin the inbox", "Write a reply"},
			Notes: "Short replies.\nNo offers.",
		}},
		{"no notes", "---\r\nname: Report\r\nwhen: Daily\r\n---\r\n1. Check sales\r\n", Skill{Name: "Report", When: "Daily", Steps: []string{"Check sales"}}},
		{"unnumbered", "---\nname: Report\nwhen: Daily\n---\nCheck sales", Skill{}},
		{"missing when", "---\nname: Report\n---\n1. Check sales", Skill{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseSkill([]byte(tc.file))
			if tc.want.Name == "" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			data, err := WriteSkill(got)
			require.NoError(t, err)
			roundTrip, err := ParseSkill(data)
			require.NoError(t, err)
			assert.Equal(t, got, roundTrip)
		})
	}
}

func TestMemory(t *testing.T) {
	for _, tc := range []struct {
		name, file string
		want       Memory
	}{
		{"paragraphs", "---\ntitle: Price: Europe\nkey: prices\n---\n\nPublic price.\n\nNo discounts.\n", Memory{Title: "Price: Europe", Key: "prices", Body: "Public price.\n\nNo discounts."}},
		{"missing front matter", "Plain text", Memory{}},
		{"empty body", "---\ntitle: Prices\n---\n", Memory{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseMemory([]byte(tc.file))
			if tc.want.Title == "" {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
			data, err := WriteMemory(got)
			require.NoError(t, err)
			roundTrip, err := ParseMemory(data)
			require.NoError(t, err)
			assert.Equal(t, got, roundTrip)
		})
	}
}
