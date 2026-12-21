package components

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// What -o prints.
type Format string

const (
	FormatTable Format = "table"
	FormatWide  Format = "wide"
	FormatName  Format = "name"
	FormatJSON  Format = "json"
	FormatYAML  Format = "yaml"
)

var formats = []Format{FormatTable, FormatWide, FormatName, FormatJSON, FormatYAML}

// The text of an empty cell.
const None = "<none>"

// Three spaces between columns.
const columnGap = "   "

// Refuses a format -o does not know, naming the ones it does.
func ParseFormat(s string) (Format, error) {
	for _, f := range formats {
		if string(f) == s {
			return f, nil
		}
	}
	names := make([]string, len(formats))
	for i, f := range formats {
		names[i] = string(f)
	}
	return "", fmt.Errorf("-o %q: the formats are %s", s, strings.Join(names, ", "))
}

// One column: its header, in capitals when printed, and whether only -o wide shows it.
type Column struct {
	Header string
	Wide   bool
}

// Rows of cells, one per column; the first column is the name.
type Table struct {
	Columns []Column
	Rows    [][]string
}

// How a command prints: colour only when the output is a terminal and --no-color is not given.
type Style struct {
	Color bool
}

// Colour for out when it is a terminal, NO_COLOR is unset and noColor is false.
func NewStyle(out io.Writer, noColor bool) Style {
	if noColor || os.Getenv("NO_COLOR") != "" {
		return Style{}
	}
	f, ok := out.(*os.File)
	if !ok {
		return Style{}
	}
	info, err := f.Stat()
	return Style{Color: err == nil && info.Mode()&os.ModeCharDevice != 0}
}

// The headers in capitals, then each row; columns aligned, three spaces apart, no border. An empty cell is <none>,
// and a wide column shows only with wide.
func (t Table) Write(out io.Writer, wide bool) error {
	lines := t.cells(wide)
	widths := make([]int, len(lines[0]))
	for _, line := range lines {
		for j, cell := range line {
			widths[j] = max(widths[j], visibleWidth(cell))
		}
	}
	var b strings.Builder
	for _, line := range lines {
		for j, cell := range line {
			b.WriteString(cell)
			if j < len(line)-1 {
				b.WriteString(strings.Repeat(" ", widths[j]-visibleWidth(cell)) + columnGap)
			}
		}
		b.WriteString("\n")
	}
	return writeString(out, b.String())
}

// The header line, then one line per row, of the columns shown.
func (t Table) cells(wide bool) [][]string {
	shown := make([]int, 0, len(t.Columns))
	for i, c := range t.Columns {
		if wide || !c.Wide {
			shown = append(shown, i)
		}
	}
	header := make([]string, len(shown))
	for j, i := range shown {
		header[j] = strings.ToUpper(t.Columns[i].Header)
	}
	lines := [][]string{header}
	for _, row := range t.Rows {
		line := make([]string, len(shown))
		for j, i := range shown {
			line[j] = None
			if i < len(row) && row[i] != "" {
				line[j] = row[i]
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// One kind/name per line, as -o name prints a list for a pipe.
func WriteNames(out io.Writer, kind string, names []string) error {
	var b strings.Builder
	for _, n := range names {
		b.WriteString(kind + "/" + n + "\n")
	}
	return writeString(out, b.String())
}

// The web API's own representation, as it sent it: indented JSON, or the same document as YAML.
func WriteDocument(out io.Writer, format Format, raw []byte) error {
	switch format {
	case FormatJSON:
		v := jsontext.Value(bytes.Clone(raw))
		if err := v.Indent(jsontext.WithIndent("  ")); err != nil {
			return fmt.Errorf("print: %w", err)
		}
		return writeString(out, string(v)+"\n")
	case FormatYAML:
		node, err := yamlNode(jsontext.NewDecoder(bytes.NewReader(raw)))
		if err != nil {
			return fmt.Errorf("print: %w", err)
		}
		var b bytes.Buffer
		enc := yaml.NewEncoder(&b)
		enc.SetIndent(2)
		if err := enc.Encode(node); err != nil {
			return fmt.Errorf("print: %w", err)
		}
		return writeString(out, b.String())
	default:
		return fmt.Errorf("print: %s is not a document format", format)
	}
}

// The items as one JSON array, printed as json or yaml: the API's own representation of each.
func WriteList(out io.Writer, format Format, items []jsontext.Value) error {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(item)
	}
	b.WriteByte(']')
	return WriteDocument(out, format, b.Bytes())
}

// The next JSON value as a YAML node, its members in the order the API sent them.
func yamlNode(dec *jsontext.Decoder) (*yaml.Node, error) {
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, fmt.Errorf("read the document: %w", err)
	}
	switch tok.Kind() {
	case '{':
		return yamlCollection(dec, &yaml.Node{Kind: yaml.MappingNode}, '}')
	case '[':
		return yamlCollection(dec, &yaml.Node{Kind: yaml.SequenceNode}, ']')
	case '"':
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: tok.String()}, nil
	case '0':
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: numberTag(tok.String()), Value: tok.String()}, nil
	case 't', 'f':
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: tok.String()}, nil
	default:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}, nil
	}
}

// The members of an object, a name before each value, or the values of an array, up to and including end.
func yamlCollection(dec *jsontext.Decoder, node *yaml.Node, end jsontext.Kind) (*yaml.Node, error) {
	for dec.PeekKind() != end {
		if node.Kind == yaml.MappingNode {
			name, err := dec.ReadToken()
			if err != nil {
				return nil, fmt.Errorf("read the document: %w", err)
			}
			node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name.String()})
		}
		child, err := yamlNode(dec)
		if err != nil {
			return nil, err
		}
		node.Content = append(node.Content, child)
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, fmt.Errorf("read the document: %w", err)
	}
	return node, nil
}

func numberTag(n string) string {
	if strings.ContainsAny(n, ".eE") {
		return "!!float"
	}
	return "!!int"
}

// The status as the web app words it: COMPLETE is PASSED and STOPPED is CANCELLED, as the web app shows them.
func StatusWord(state string) string {
	switch state {
	case "COMPLETE":
		return "PASSED"
	case "STOPPED":
		return "CANCELLED"
	default:
		return state
	}
}

type statusLook struct {
	symbol string
	color  string
}

var statusLooks = map[string]statusLook{
	"PASSED":     {symbol: "✓", color: "\x1b[32m"},
	"FAILED":     {symbol: "✗", color: "\x1b[31m"},
	"ERRORED":    {symbol: "!", color: "\x1b[31m"},
	"CANCELLED":  {symbol: "⊘", color: "\x1b[33m"},
	"CANCELLING": {symbol: "⊘", color: "\x1b[33m"},
	"RUNNING":    {symbol: "▶", color: "\x1b[36m"},
	"STARTING":   {symbol: "▶", color: "\x1b[36m"},
	"PENDING":    {symbol: "·"},
	"SKIPPED":    {symbol: "·"},
	"INVALID":    {symbol: "✗", color: "\x1b[31m"},
	"VALID":      {symbol: "✓", color: "\x1b[32m"},
}

const resetColor = "\x1b[0m"

// The status's word, coloured when the style allows: a table's STATUS cell.
func (s Style) Word(state string) string {
	word := StatusWord(state)
	look := statusLooks[word]
	if !s.Color || look.color == "" {
		return word
	}
	return look.color + word + resetColor
}

// The status's symbol and word, never colour alone: a result line.
func (s Style) Status(state string) string {
	word := StatusWord(state)
	look, ok := statusLooks[word]
	if !ok {
		return word
	}
	return look.symbol + " " + s.Word(state)
}

// The width a terminal shows: colour codes take none.
func visibleWidth(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			end := strings.IndexByte(s[i:], 'm')
			if end < 0 {
				break
			}
			i += end + 1
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
		n++
	}
	return n
}

func writeString(out io.Writer, s string) error {
	if _, err := io.WriteString(out, s); err != nil {
		return fmt.Errorf("print: %w", err)
	}
	return nil
}
