// Package jsonedit changes one place in a JSON file that somebody else wrote.
// Everything outside that place keeps its bytes: the order of the keys, the
// indentation, blank lines and line ends.
package jsonedit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Each is a step in a path that stands for every item of an array.
const Each = "*"

// ErrNotPlain means the text is not strict JSON, for example it has comments.
var ErrNotPlain = errors.New("not plain JSON")

type span struct{ start, end int }

type child struct {
	span         // with the key, for a member of an object
	name  string // empty for an item of an array
	value span
}

// Has reports whether match accepts an item of the array at path.
func Has(text []byte, match func(json.RawMessage) bool, path ...string) bool {
	return json.Valid(text) && find(text, root(text), path, match) != nil
}

// Append adds value to the end of the array at path, and creates the objects
// and the array on the way when they are missing. An empty text is a new file.
func Append(text []byte, value any, path ...string) ([]byte, error) {
	if len(bytes.TrimSpace(text)) == 0 {
		text = []byte("{}\n")
	}
	if !json.Valid(text) {
		return nil, ErrNotPlain
	}
	at := root(text)
	for i, name := range path {
		if text[at.start] != '{' {
			return nil, fmt.Errorf("%s is not an object", place(path[:i]))
		}
		next, ok := member(text, at, name)
		if !ok {
			value = []any{value}
			for _, name := range slices.Backward(path[i+1:]) {
				value = map[string]any{name: value}
			}
			return insert(text, at, name, value)
		}
		at = next.value
	}
	if text[at.start] != '[' {
		return nil, fmt.Errorf("%s is not a list", place(path))
	}
	return insert(text, at, "", value)
}

// Remove takes every item that match accepts out of the array at path. What
// became empty by that goes too: the array, and the objects around it.
func Remove(text []byte, match func(json.RawMessage) bool, path ...string) ([]byte, error) {
	if len(bytes.TrimSpace(text)) == 0 {
		return text, nil
	}
	if !json.Valid(text) {
		return nil, ErrNotPlain
	}
	for {
		chain := find(text, root(text), path, match)
		if chain == nil {
			return text, nil
		}
		at := len(chain) - 1
		// An item that lost its list is of no use, whatever else it holds.
		for at > 0 && (len(chain[at].kids) == 1 || path[at-1] == Each) {
			at--
		}
		text = drop(text, chain[at])
	}
}

type step struct {
	in    span
	kids  []child
	index int
}

// find returns the way down to the first item that match accepts.
func find(text []byte, at span, path []string, match func(json.RawMessage) bool) []step {
	want := byte('{')
	if len(path) == 0 || path[0] == Each {
		want = '['
	}
	if text[at.start] != want {
		return nil
	}
	kids := children(text, at)
	for i, kid := range kids {
		here := step{at, kids, i}
		if len(path) == 0 {
			if match(json.RawMessage(text[kid.value.start:kid.value.end])) {
				return []step{here}
			}
			continue
		}
		if path[0] != Each && path[0] != kid.name {
			continue
		}
		if rest := find(text, kid.value, path[1:], match); rest != nil {
			return append([]step{here}, rest...)
		}
	}
	return nil
}

func drop(text []byte, s step) []byte {
	kid := s.kids[s.index]
	gap := kid.span
	switch {
	case len(s.kids) == 1:
		gap = span{s.in.start + 1, s.in.end - 1}
	case s.index > 0:
		gap.start = s.kids[s.index-1].end
	default:
		gap.end = s.kids[1].start
	}
	return slices.Concat(text[:gap.start], text[gap.end:])
}

func insert(text []byte, in span, name string, value any) ([]byte, error) {
	kids := children(text, in)
	newline, unit := style(text)
	indent := lineIndent(text, in.start)
	inline := len(kids) > 0 && !bytes.ContainsRune(text[in.start:in.end], '\n')

	var body []byte
	var err error
	if inline {
		body, err = json.Marshal(value)
	} else {
		body, err = json.MarshalIndent(value, indent+unit, unit)
	}
	if err != nil {
		return nil, err
	}
	entry := strings.ReplaceAll(string(body), "\n", newline)
	if name != "" {
		key, err := json.Marshal(name)
		if err != nil {
			return nil, err
		}
		entry = string(key) + ": " + entry
	}
	switch {
	case inline:
		return splice(text, span{kids[len(kids)-1].end, kids[len(kids)-1].end}, ", "+entry), nil
	case len(kids) > 0:
		end := kids[len(kids)-1].end
		return splice(text, span{end, end}, ","+newline+indent+unit+entry), nil
	default:
		return splice(text, span{in.start + 1, in.end - 1}, newline+indent+unit+entry+newline+indent), nil
	}
}

func splice(text []byte, at span, with string) []byte {
	return slices.Concat(text[:at.start], []byte(with), text[at.end:])
}

// style reads the line end and one level of indentation from the file.
func style(text []byte) (newline, unit string) {
	newline, unit = "\n", "  "
	if bytes.Contains(text, []byte("\r\n")) {
		newline = "\r\n"
	}
	if kids := children(text, root(text)); len(kids) > 0 {
		if indent := lineIndent(text, kids[0].start); indent != "" {
			unit = indent
		}
	}
	return newline, unit
}

func lineIndent(text []byte, at int) string {
	line := text[bytes.LastIndexByte(text[:at], '\n')+1:]
	return string(line[:len(line)-len(bytes.TrimLeft(line, " \t"))])
}

func place(path []string) string {
	if len(path) == 0 {
		return "the file"
	}
	return fmt.Sprintf("%q", strings.Join(path, "."))
}

// ── Reading, for text that json.Valid accepted ──────────────────────────────

func root(text []byte) span {
	start := space(text, 0)
	return span{start, skip(text, start)}
}

func member(text []byte, in span, name string) (child, bool) {
	kids := children(text, in)
	// Of two members with one name, JSON readers take the last.
	for _, kid := range slices.Backward(kids) {
		if kid.name == name {
			return kid, true
		}
	}
	return child{}, false
}

func children(text []byte, in span) []child {
	if text[in.start] != '{' && text[in.start] != '[' {
		return nil
	}
	var kids []child
	for i := in.start + 1; ; {
		i = space(text, i)
		switch text[i] {
		case '}', ']':
			return kids
		case ',':
			i++
			continue
		}
		kid := child{span: span{start: i}}
		if text[in.start] == '{' {
			end := skip(text, i)
			_ = json.Unmarshal(text[i:end], &kid.name)
			i = space(text, space(text, end)+1) // over the colon
		}
		kid.value.start = i
		i = skip(text, i)
		kid.value.end, kid.end = i, i
		kids = append(kids, kid)
	}
}

func space(text []byte, i int) int {
	for i < len(text) && strings.IndexByte(" \t\r\n", text[i]) >= 0 {
		i++
	}
	return i
}

// skip returns the end of the value that starts at i.
func skip(text []byte, i int) int {
	depth := 0
	for ; i < len(text); i++ {
		switch text[i] {
		case '"':
			for i++; text[i] != '"'; i++ {
				if text[i] == '\\' {
					i++
				}
			}
			if depth == 0 {
				return i + 1
			}
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				return i // the end of a number, true, false or null
			}
			if depth--; depth == 0 {
				return i + 1
			}
		case ',', ' ', '\t', '\r', '\n':
			if depth == 0 {
				return i
			}
		}
	}
	return i
}
