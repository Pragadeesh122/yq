//go:build !yq_notoml

package yqlib

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"github.com/fatih/color"
)

type tomlEncoder struct {
	wroteRootAttr bool       // Track if we wrote root-level attributes before tables
	units         []tomlUnit // Collected table / array-of-table sections awaiting emission
	preorder      int        // DFS discovery counter used as a stable sort tie-breaker
	prefs         TomlPreferences
}

func NewTomlEncoder() Encoder {
	return NewTomlEncoderWithPrefs(ConfiguredTomlPreferences)
}

func NewTomlEncoderWithPrefs(prefs TomlPreferences) Encoder {
	return &tomlEncoder{prefs: prefs}
}

func (te *tomlEncoder) Encode(writer io.Writer, node *CandidateNode) error {
	if node.Kind != MappingNode {
		// For standalone selections, TOML tests expect raw value for scalars
		if node.Kind == ScalarNode {
			return writeString(writer, node.Value+"\n")
		}
		return fmt.Errorf("TOML encoder expects a mapping at the root level")
	}

	// Encode to a buffer first if colors are enabled
	var buf bytes.Buffer
	var targetWriter io.Writer
	targetWriter = writer
	if te.prefs.ColorsEnabled {
		targetWriter = &buf
	}

	// Encode a root mapping as a sequence of attributes, tables, and arrays of tables
	if err := te.encodeRootMapping(targetWriter, node); err != nil {
		return err
	}

	if te.prefs.ColorsEnabled {
		colourised := te.colorizeToml(buf.Bytes())
		_, err := writer.Write(colourised)
		return err
	}

	return nil
}

func (te *tomlEncoder) PrintDocumentSeparator(_ io.Writer) error {
	return nil
}

func (te *tomlEncoder) PrintLeadingContent(_ io.Writer, _ string) error {
	return nil
}

func (te *tomlEncoder) CanHandleAliases() bool {
	return false
}

// ---- helpers ----

// tomlKey returns the key quoted if it contains characters that are not valid
// in a TOML bare key. TOML bare keys may only contain ASCII letters, ASCII
// digits, underscores, and dashes.
func tomlKey(key string) string {
	if key == "" {
		return `""`
	}
	for _, r := range key {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return fmt.Sprintf("%q", key)
		}
	}
	return key
}

// tomlDottedKey joins path components, quoting any that require it.
func tomlDottedKey(path []string) string {
	parts := make([]string, len(path))
	for i, p := range path {
		parts[i] = tomlKey(p)
	}
	return strings.Join(parts, ".")
}

func (te *tomlEncoder) writeComment(w io.Writer, comment string) error {
	if comment == "" {
		return nil
	}
	lines := strings.Split(comment, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "#") {
			line = "# " + line
		}
		if _, err := w.Write([]byte(line + "\n")); err != nil {
			return err
		}
	}
	return nil
}

func (te *tomlEncoder) formatScalar(node *CandidateNode) string {
	switch node.Tag {
	case "!!str":
		// Quote strings per TOML spec
		return fmt.Sprintf("%q", node.Value)
	case "!!bool", "!!int", "!!float":
		return node.Value
	case "!!null":
		// TOML does not have null; encode as empty string
		return `""`
	default:
		return node.Value
	}
}

// tomlUnit is a single emit-able TOML section: either a `[table]` header backed
// by a mapping node, or an `[[array]]` header backed by a sequence node. The
// encoder collects units up front, sorts them by the definition order the
// decoder recorded on the entry's key node (issue #2853), and only then writes
// them so that tables and sub-tables come out in document order rather than
// collapsed into their parent.
//
// Units nested inside an array-of-tables element cannot take part in that
// global sort: a `[a.b]` header binds to the most recently declared `[[a]]`
// header, so hoisting it out of its element's region would silently re-attach
// (or lose) its data. Those units are kept per element in entrySubs and are
// written inline, right after their element's `[[a]]` header and attributes.
type tomlUnit struct {
	path        []string
	node        *CandidateNode
	order       int
	preorder    int
	isArray     bool
	blankBefore bool // array of tables that follows the blank-line-before rule (root / transparent)
	entrySubs   [][]tomlUnit
}

// tomlUnitUnordered is the sort key of a unit whose entry key carries no
// decoder-assigned definition order: tables added by an expression, or trees
// coming from other formats (YAML / JSON input). Unordered units sort after
// every decoded table, and among themselves in tree order.
const tomlUnitUnordered = math.MaxInt

// hasTomlAttrs reports whether a mapping emits any attributes directly under its
// own header (scalars, inline tables, or non-array-of-tables sequences). A
// mapping with none of these is an implicit parent whose own header is omitted.
func hasTomlAttrs(m *CandidateNode) bool {
	for i := 0; i+1 < len(m.Content); i += 2 {
		v := m.Content[i+1]
		if v.Kind == ScalarNode && v.Tag != "!!null" {
			return true
		}
		if v.Kind == MappingNode && v.EncodeHint == EncodeHintInline {
			return true
		}
		if v.Kind == SequenceNode && !isTomlArrayOfTables(v) {
			return true
		}
	}
	return false
}

// minTomlOrder returns the earliest table definition order recorded anywhere
// inside m (on the keys of its sub-table mappings and array-of-tables entries,
// recursively). Returns -1 if nothing is tagged, which happens for trees not
// produced by the TOML decoder.
func minTomlOrder(m *CandidateNode) int {
	if m == nil {
		return -1
	}
	minOrder := -1
	consider := func(candidate int) {
		if candidate >= 0 && (minOrder < 0 || candidate < minOrder) {
			minOrder = candidate
		}
	}
	considerPair := func(keyNode, v *CandidateNode) {
		consider(tomlKeyDefinitionOrder(keyNode))
		switch v.Kind {
		case MappingNode:
			if v.EncodeHint != EncodeHintInline {
				consider(minTomlOrder(v))
			}
		case SequenceNode:
			if isTomlArrayOfTables(v) {
				consider(minTomlOrder(v))
			}
		}
	}
	switch m.Kind {
	case MappingNode:
		for i := 0; i+1 < len(m.Content); i += 2 {
			considerPair(m.Content[i], m.Content[i+1])
		}
	case SequenceNode:
		for _, it := range m.Content {
			if it.Kind == MappingNode {
				consider(minTomlOrder(it))
			}
		}
	}
	return minOrder
}

// tomlUnitOrder resolves the sort order for a collected unit: the definition
// order recorded on the entry's key node when present, otherwise the earliest
// order of any table nested inside it, and finally tomlUnitUnordered so that
// untagged units sort last (in tree order) instead of being hoisted ahead of
// decoded tables.
func tomlUnitOrder(keyNode *CandidateNode, node *CandidateNode) int {
	if order := tomlKeyDefinitionOrder(keyNode); order >= 0 {
		return order
	}
	if order := minTomlOrder(node); order >= 0 {
		return order
	}
	return tomlUnitUnordered
}

// makeTomlUnit fills in the sort metadata of a collected unit: its definition
// order (resolved from the owning key node) and a tree-discovery (preorder)
// counter used as a stable tie-breaker.
func (te *tomlEncoder) makeTomlUnit(keyNode *CandidateNode, unit tomlUnit) tomlUnit {
	unit.order = tomlUnitOrder(keyNode, unit.node)
	unit.preorder = te.preorder
	te.preorder++
	return unit
}

func (te *tomlEncoder) encodeRootMapping(w io.Writer, node *CandidateNode) error {
	te.wroteRootAttr = false // Reset state
	te.units = te.units[:0]  // Reset the collected table sections
	te.preorder = 0

	// Write root head comment if present (at the very beginning, no leading blank line)
	if node.HeadComment != "" {
		if err := te.writeComment(w, node.HeadComment); err != nil {
			return err
		}
	}

	// Root-level attributes (scalars and non-array-of-tables sequences) always
	// precede every table header, so emit them first in document order.
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valNode := node.Content[i+1]
		if isTomlAttribute(valNode) {
			if err := te.encodeTopLevelEntry(w, []string{keyNode.Value}, valNode); err != nil {
				return err
			}
		}
	}

	// Collect every table / array-of-tables section, then emit them in definition
	// order. This is what keeps a sub-table declared after intervening siblings
	// (e.g. [dependencies.clap] after [target.*]) from being hoisted up under its
	// parent. Inline tables in this position are written in place (they are key =
	// { ... } attributes rendered after the plain attributes, as historically).
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valNode := node.Content[i+1]
		if isTomlAttribute(valNode) {
			continue
		}
		if valNode.Kind == MappingNode && valNode.EncodeHint == EncodeHintInline {
			if err := te.writeInlineTableAttribute(w, keyNode.Value, valNode); err != nil {
				return err
			}
			continue
		}
		units, err := te.collectRootEntry(keyNode, []string{keyNode.Value}, valNode)
		if err != nil {
			return err
		}
		te.units = append(te.units, units...)
	}

	if err := te.emitUnits(w); err != nil {
		return err
	}
	return nil
}

// encodeTopLevelEntry encodes a key/value at the root during the attribute
// pass: scalars, arrays, inline tables, and (historically) any root sequence
// whose elements are all mappings, which is written in place as an
// [[array-of-tables]] section.
func (te *tomlEncoder) encodeTopLevelEntry(w io.Writer, path []string, node *CandidateNode) error {
	if len(path) == 0 {
		return fmt.Errorf("cannot encode TOML entry with empty path")
	}

	key := path[len(path)-1]
	switch node.Kind {
	case ScalarNode:
		return te.writeAttribute(w, key, node)
	case SequenceNode:
		if len(node.Content) == 0 {
			return te.writeArrayAttribute(w, key, node)
		}
		// A root-level sequence whose elements are all mappings is emitted as an
		// array of tables in place (this mirrors the historical root dispatch,
		// which treated every all-mapping sequence — including inline-table
		// elements — as a [[array]], unlike the narrower isTomlArrayOfTables used
		// for nested arrays).
		allMaps := true
		for _, it := range node.Content {
			if it.Kind != MappingNode {
				allMaps = false
				break
			}
		}
		if allMaps {
			unit := te.makeTomlUnit(nil, tomlUnit{path: path, node: node, isArray: true, blankBefore: true})
			unit.entrySubs = te.collectEntrySubs(path, node)
			return te.emitAotUnit(w, unit)
		}
		return te.writeArrayAttribute(w, key, node)
	case MappingNode:
		if node.EncodeHint == EncodeHintInline {
			return te.writeInlineTableAttribute(w, key, node)
		}
		te.units = append(te.units, te.collectMappingUnits(nil, path, node)...)
		return nil
	default:
		return fmt.Errorf("unsupported node kind for TOML: %v", node.Kind)
	}
}

// collectRootEntry collects a non-attribute root-level value (a separate
// mapping or an array of tables) into units awaiting definition-ordered
// emission.
func (te *tomlEncoder) collectRootEntry(keyNode *CandidateNode, path []string, node *CandidateNode) ([]tomlUnit, error) {
	switch node.Kind {
	case SequenceNode:
		if isTomlArrayOfTables(node) {
			return te.collectArrayUnit(keyNode, path, node, true), nil
		}
		return nil, fmt.Errorf("unexpected array at root table position")
	case MappingNode:
		return te.collectMappingUnits(keyNode, path, node), nil
	default:
		return nil, fmt.Errorf("unsupported node kind for TOML: %v", node.Kind)
	}
}

func isTomlArrayOfTables(seq *CandidateNode) bool {
	if len(seq.Content) == 0 {
		return false
	}
	for _, it := range seq.Content {
		if it.Kind != MappingNode || it.EncodeHint == EncodeHintInline {
			return false
		}
	}
	return true
}

func isTomlAttribute(node *CandidateNode) bool {
	if node.Kind == ScalarNode {
		return true
	}
	return node.Kind == SequenceNode && !isTomlArrayOfTables(node)
}

func (te *tomlEncoder) writeAttribute(w io.Writer, key string, value *CandidateNode) error {
	if value.Tag == "!!null" {
		return nil
	}

	te.wroteRootAttr = true // Mark that we wrote a root attribute

	// Write head comment before the attribute
	if err := te.writeComment(w, value.HeadComment); err != nil {
		return err
	}

	// Write the attribute
	line := tomlKey(key) + " = " + te.formatScalar(value)

	// Add line comment if present
	if value.LineComment != "" {
		lineComment := strings.TrimSpace(value.LineComment)
		if !strings.HasPrefix(lineComment, "#") {
			lineComment = "# " + lineComment
		}
		line += "  " + lineComment
	}

	_, err := w.Write([]byte(line + "\n"))
	return err
}

func (te *tomlEncoder) writeArrayAttribute(w io.Writer, key string, seq *CandidateNode) error {
	te.wroteRootAttr = true // Mark that we wrote a root attribute

	// Write head comment before the array
	if err := te.writeComment(w, seq.HeadComment); err != nil {
		return err
	}

	// Handle empty arrays
	if len(seq.Content) == 0 {
		line := tomlKey(key) + " = []"
		if seq.LineComment != "" {
			lineComment := strings.TrimSpace(seq.LineComment)
			if !strings.HasPrefix(lineComment, "#") {
				lineComment = "# " + lineComment
			}
			line += "  " + lineComment
		}
		_, err := w.Write([]byte(line + "\n"))
		return err
	}

	// Check if any array elements have head comments - if so, use multiline format
	hasElementComments := false
	for _, it := range seq.Content {
		if it.HeadComment != "" {
			hasElementComments = true
			break
		}
	}

	if hasElementComments {
		// Write multiline array format with comments
		if _, err := w.Write([]byte(tomlKey(key) + " = [\n")); err != nil {
			return err
		}

		for i, it := range seq.Content {
			// Write head comment for this element
			if it.HeadComment != "" {
				commentLines := strings.Split(it.HeadComment, "\n")
				for _, commentLine := range commentLines {
					if strings.TrimSpace(commentLine) != "" {
						if !strings.HasPrefix(strings.TrimSpace(commentLine), "#") {
							commentLine = "# " + commentLine
						}
						if _, err := w.Write([]byte("  " + commentLine + "\n")); err != nil {
							return err
						}
					}
				}
			}

			// Write the element value
			var itemStr string
			switch it.Kind {
			case ScalarNode:
				itemStr = te.formatScalar(it)
			case SequenceNode:
				nested, err := te.sequenceToInlineArray(it)
				if err != nil {
					return err
				}
				itemStr = nested
			case MappingNode:
				inline, err := te.mappingToInlineTable(it)
				if err != nil {
					return err
				}
				itemStr = inline
			case AliasNode:
				return fmt.Errorf("aliases are not supported in TOML")
			default:
				return fmt.Errorf("unsupported array item kind: %v", it.Kind)
			}

			// Always add trailing comma in multiline arrays
			itemStr += ","

			if _, err := w.Write([]byte("  " + itemStr + "\n")); err != nil {
				return err
			}

			// Add blank line between elements (except after the last one)
			if i < len(seq.Content)-1 {
				if _, err := w.Write([]byte("\n")); err != nil {
					return err
				}
			}
		}

		if _, err := w.Write([]byte("]\n")); err != nil {
			return err
		}
		return nil
	}

	// Join scalars or nested arrays recursively into TOML array syntax
	items := make([]string, 0, len(seq.Content))
	for _, it := range seq.Content {
		switch it.Kind {
		case ScalarNode:
			items = append(items, te.formatScalar(it))
		case SequenceNode:
			// Nested arrays: encode inline
			nested, err := te.sequenceToInlineArray(it)
			if err != nil {
				return err
			}
			items = append(items, nested)
		case MappingNode:
			// Inline table inside array
			inline, err := te.mappingToInlineTable(it)
			if err != nil {
				return err
			}
			items = append(items, inline)
		case AliasNode:
			return fmt.Errorf("aliases are not supported in TOML")
		default:
			return fmt.Errorf("unsupported array item kind: %v", it.Kind)
		}
	}

	line := tomlKey(key) + " = [" + strings.Join(items, ", ") + "]"

	// Add line comment if present
	if seq.LineComment != "" {
		lineComment := strings.TrimSpace(seq.LineComment)
		if !strings.HasPrefix(lineComment, "#") {
			lineComment = "# " + lineComment
		}
		line += "  " + lineComment
	}

	_, err := w.Write([]byte(line + "\n"))
	return err
}

func (te *tomlEncoder) sequenceToInlineArray(seq *CandidateNode) (string, error) {
	items := make([]string, 0, len(seq.Content))
	for _, it := range seq.Content {
		switch it.Kind {
		case ScalarNode:
			items = append(items, te.formatScalar(it))
		case SequenceNode:
			nested, err := te.sequenceToInlineArray(it)
			if err != nil {
				return "", err
			}
			items = append(items, nested)
		case MappingNode:
			inline, err := te.mappingToInlineTable(it)
			if err != nil {
				return "", err
			}
			items = append(items, inline)
		default:
			return "", fmt.Errorf("unsupported array item kind: %v", it.Kind)
		}
	}
	return "[" + strings.Join(items, ", ") + "]", nil
}

func (te *tomlEncoder) mappingToInlineTable(m *CandidateNode) (string, error) {
	// key = { a = 1, b = "x" }
	parts := make([]string, 0, len(m.Content)/2)
	for i := 0; i < len(m.Content); i += 2 {
		k := m.Content[i].Value
		v := m.Content[i+1]
		switch v.Kind {
		case ScalarNode:
			if v.Tag == "!!null" {
				continue
			}
			parts = append(parts, fmt.Sprintf("%s = %s", tomlKey(k), te.formatScalar(v)))
		case SequenceNode:
			// inline array in inline table
			arr, err := te.sequenceToInlineArray(v)
			if err != nil {
				return "", err
			}
			parts = append(parts, fmt.Sprintf("%s = %s", tomlKey(k), arr))
		case MappingNode:
			// nested inline table
			inline, err := te.mappingToInlineTable(v)
			if err != nil {
				return "", err
			}
			parts = append(parts, fmt.Sprintf("%s = %s", tomlKey(k), inline))
		default:
			return "", fmt.Errorf("unsupported inline table value kind: %v", v.Kind)
		}
	}
	return "{ " + strings.Join(parts, ", ") + " }", nil
}

func (te *tomlEncoder) writeInlineTableAttribute(w io.Writer, key string, m *CandidateNode) error {
	inline, err := te.mappingToInlineTable(m)
	if err != nil {
		return err
	}

	te.wroteRootAttr = true

	if err := te.writeComment(w, m.HeadComment); err != nil {
		return err
	}

	line := tomlKey(key) + " = " + inline
	if m.LineComment != "" {
		lineComment := strings.TrimSpace(m.LineComment)
		if !strings.HasPrefix(lineComment, "#") {
			lineComment = "# " + lineComment
		}
		line += "  " + lineComment
	}

	_, err = w.Write([]byte(line + "\n"))
	return err
}

func (te *tomlEncoder) writeTableHeader(w io.Writer, path []string, m *CandidateNode) error {
	// Add blank line before table header (or before comment if present) if we wrote root attributes
	needsBlankLine := te.wroteRootAttr
	if needsBlankLine {
		if _, err := w.Write([]byte("\n")); err != nil {
			return err
		}
		te.wroteRootAttr = false // Only add once
	}

	// Write head comment before the table header
	if m.HeadComment != "" {
		if err := te.writeComment(w, m.HeadComment); err != nil {
			return err
		}
	}

	// Write table header [a.b.c]
	header := "[" + tomlDottedKey(path) + "]\n"
	_, err := w.Write([]byte(header))
	return err
}

// collectMappingUnits collects the units for a mapping reached at path: either
// a single table unit for this mapping (when it has attributes or is empty),
// or, for an implicit parent with no own attributes, the units of its children
// in place of its own. keyNode is the mapping key owning this node, which may
// carry the decoder-assigned definition order.
func (te *tomlEncoder) collectMappingUnits(keyNode *CandidateNode, path []string, m *CandidateNode) []tomlUnit {
	if hasTomlAttrs(m) || len(m.Content) == 0 {
		unit := te.makeTomlUnit(keyNode, tomlUnit{path: path, node: m})
		// Arrays declared directly under this table are body arrays and never take
		// a leading blank line (matching the historical body layout).
		return append([]tomlUnit{unit}, te.collectChildren(path, m, tomlChildrenArraysFirst)...)
	}
	return te.collectChildren(path, m, tomlChildrenContentOrder)
}

// tomlChildLayout describes how the table / array-of-table sections nested
// directly under a mapping were historically emitted, and therefore how they
// are collected.
type tomlChildLayout int

const (
	// tomlChildrenContentOrder walks an implicit parent's children in content
	// order, interleaving [[arrays]] and [sub-tables] as they appear in the tree
	// (the historical recursive-descent layout for attribute-less mappings).
	tomlChildrenContentOrder tomlChildLayout = iota
	// tomlChildrenArraysFirst walks a table body: array-of-table sections are
	// collected before any sub-table sections (the historical table-body layout,
	// attributes first, then [[arrays]], then [sub-tables]).
	tomlChildrenArraysFirst
)

// collectChildren collects the table and array-of-table units nested directly
// under m. Attributes are skipped because they are written with the owning
// unit's header.
func (te *tomlEncoder) collectChildren(path []string, m *CandidateNode, layout tomlChildLayout) []tomlUnit {
	var units []tomlUnit
	if layout == tomlChildrenArraysFirst {
		for i := 0; i+1 < len(m.Content); i += 2 {
			k := m.Content[i]
			v := m.Content[i+1]
			if v.Kind == SequenceNode && isTomlArrayOfTables(v) {
				units = append(units, te.collectArrayUnit(k, append(append([]string{}, path...), k.Value), v, false)...)
			}
		}
		for i := 0; i+1 < len(m.Content); i += 2 {
			k := m.Content[i]
			v := m.Content[i+1]
			if v.Kind == MappingNode && v.EncodeHint != EncodeHintInline {
				units = append(units, te.collectMappingUnits(k, append(append([]string{}, path...), k.Value), v)...)
			}
		}
		return units
	}

	// Implicit parent: a single pass in content order. Arrays found here follow
	// the "blank line before [[array]]" rule (matching the historical layout for
	// attribute-less mappings).
	for i := 0; i+1 < len(m.Content); i += 2 {
		k := m.Content[i]
		v := m.Content[i+1]
		switch {
		case v.Kind == SequenceNode && isTomlArrayOfTables(v):
			units = append(units, te.collectArrayUnit(k, append(append([]string{}, path...), k.Value), v, true)...)
		case v.Kind == MappingNode && v.EncodeHint != EncodeHintInline:
			units = append(units, te.collectMappingUnits(k, append(append([]string{}, path...), k.Value), v)...)
		}
	}
	return units
}

// collectArrayUnit collects an array-of-tables section together with the units
// declared inside each of its elements. The element units stay with the array
// unit (they are emitted per element by emitAotUnit): [[a]] headers consume
// following [a.b] sections positionally, so those sections must never be
// re-sorted past the element they belong to.
func (te *tomlEncoder) collectArrayUnit(keyNode *CandidateNode, path []string, seq *CandidateNode, blankBefore bool) []tomlUnit {
	unit := te.makeTomlUnit(keyNode, tomlUnit{path: path, node: seq, isArray: true, blankBefore: blankBefore})
	unit.entrySubs = te.collectEntrySubs(path, seq)
	return []tomlUnit{unit}
}

// collectEntrySubs collects the units nested inside each element of an
// array-of-tables. Units inside an element follow the no-blank body rule.
func (te *tomlEncoder) collectEntrySubs(path []string, seq *CandidateNode) [][]tomlUnit {
	subs := make([][]tomlUnit, len(seq.Content))
	for i, entry := range seq.Content {
		if entry.Kind == MappingNode {
			subs[i] = te.collectChildren(path, entry, tomlChildrenArraysFirst)
		}
	}
	return subs
}

// emitUnits sorts the collected sections by the definition order the decoder
// recorded and writes them. The sort keeps tree (preorder) position as the
// tie-breaker, so trees without decoder-assigned ordering (e.g. YAML / JSON
// input, or tables added by an expression) keep the previous tree-order output
// byte for byte, and unordered tables are emitted after all decoded tables.
func (te *tomlEncoder) emitUnits(w io.Writer) error {
	return te.emitRegion(w, te.units)
}

// emitRegion sorts a set of units by definition order and emits them. It is
// used both for the top-level queue and for the units nested inside each
// array-of-tables element.
func (te *tomlEncoder) emitRegion(w io.Writer, units []tomlUnit) error {
	sort.SliceStable(units, func(i, j int) bool {
		if units[i].order != units[j].order {
			return units[i].order < units[j].order
		}
		return units[i].preorder < units[j].preorder
	})

	for _, unit := range units {
		var err error
		if unit.isArray {
			err = te.emitAotUnit(w, unit)
		} else {
			// Every collected non-array unit is a separate (non-inline) mapping:
			// collection is gated on the node kind, exactly like the historical
			// encodeSeparateMapping, which emitted such mappings regardless of tag.
			err = te.emitTableUnit(w, unit)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// emitTableUnit writes a single `[a.b.c]` header plus its own attributes. Child
// sub-tables and nested arrays were collected as separate units and are emitted
// from the sorted queue.
func (te *tomlEncoder) emitTableUnit(w io.Writer, unit tomlUnit) error {
	if err := te.writeTableHeader(w, unit.path, unit.node); err != nil {
		return err
	}
	return te.emitBodyAttrs(w, unit.node)
}

// emitAotUnit writes one `[[a.b.c]]` header per array element, that element's
// own attributes, and then the units nested inside that element (kept in
// element order so sub-table sections bind to the right array entry).
func (te *tomlEncoder) emitAotUnit(w io.Writer, unit tomlUnit) error {
	dotted := tomlDottedKey(unit.path)
	if unit.blankBefore && te.wroteRootAttr {
		if _, err := w.Write([]byte("\n")); err != nil {
			return err
		}
		te.wroteRootAttr = false
	}
	for i, it := range unit.node.Content {
		if _, err := w.Write([]byte("[[" + dotted + "]]\n")); err != nil {
			return err
		}
		if err := te.emitBodyAttrs(w, it); err != nil {
			return err
		}
		if i < len(unit.entrySubs) {
			if err := te.emitRegion(w, unit.entrySubs[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

// emitBodyAttrs writes the direct attributes of a mapping: scalars, inline tables
// and non-array-of-tables sequences. Sub-tables are handled by the unit queue.
func (te *tomlEncoder) emitBodyAttrs(w io.Writer, m *CandidateNode) error {
	for i := 0; i < len(m.Content); i += 2 {
		k := m.Content[i].Value
		v := m.Content[i+1]
		switch v.Kind {
		case ScalarNode:
			if err := te.writeAttribute(w, k, v); err != nil {
				return err
			}
		case MappingNode:
			if v.EncodeHint == EncodeHintInline {
				if err := te.writeInlineTableAttribute(w, k, v); err != nil {
					return err
				}
			}
		case SequenceNode:
			if !isTomlArrayOfTables(v) {
				if err := te.writeArrayAttribute(w, k, v); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// colorizeToml applies syntax highlighting to TOML output using fatih/color
func (te *tomlEncoder) colorizeToml(input []byte) []byte {
	toml := string(input)
	result := strings.Builder{}

	// Force color output (don't check for TTY)
	color.NoColor = false

	// Create color functions for different token types
	// Use EnableColor() to ensure colors work even when NO_COLOR env is set
	commentColorObj := color.New(color.FgHiBlack)
	commentColorObj.EnableColor()
	stringColorObj := color.New(color.FgGreen)
	stringColorObj.EnableColor()
	numberColorObj := color.New(color.FgHiMagenta)
	numberColorObj.EnableColor()
	keyColorObj := color.New(color.FgCyan)
	keyColorObj.EnableColor()
	boolColorObj := color.New(color.FgHiMagenta)
	boolColorObj.EnableColor()
	sectionColorObj := color.New(color.FgYellow, color.Bold)
	sectionColorObj.EnableColor()

	commentColor := commentColorObj.SprintFunc()
	stringColor := stringColorObj.SprintFunc()
	numberColor := numberColorObj.SprintFunc()
	keyColor := keyColorObj.SprintFunc()
	boolColor := boolColorObj.SprintFunc()
	sectionColor := sectionColorObj.SprintFunc()

	// Simple tokenization for TOML colouring
	i := 0
	for i < len(toml) {
		ch := toml[i]

		// Comments - from # to end of line
		if ch == '#' {
			end := i
			for end < len(toml) && toml[end] != '\n' {
				end++
			}
			result.WriteString(commentColor(toml[i:end]))
			i = end
			continue
		}

		// Table sections - [section] or [[array]]
		// Only treat '[' as a table section if it appears at the start of the line
		// (possibly after whitespace). This avoids incorrectly colouring inline arrays like
		// "ports = [8000, 8001]" as table sections.
		if ch == '[' {
			isSectionHeader := true
			if i > 0 {
				isSectionHeader = false
				j := i - 1
				for j >= 0 && toml[j] != '\n' {
					if toml[j] != ' ' && toml[j] != '\t' && toml[j] != '\r' {
						// Found a non-whitespace character before this '[' on the same line,
						// so this is not a table header.
						break
					}
					j--
				}
				if j < 0 || toml[j] == '\n' {
					// Reached the start of the string or a newline without encountering
					// any non-whitespace, so '[' is at the logical start of the line.
					isSectionHeader = true
				}
			}
			if isSectionHeader {
				end := i + 1
				// Check for [[
				if end < len(toml) && toml[end] == '[' {
					end++
				}
				// Find closing ]
				for end < len(toml) && toml[end] != ']' {
					end++
				}
				// Include closing ]
				if end < len(toml) {
					end++
					// Check for ]]
					if end < len(toml) && toml[end] == ']' {
						end++
					}
				}
				result.WriteString(sectionColor(toml[i:end]))
				i = end
				continue
			}
		}

		// Strings - quoted text (double or single quotes)
		if ch == '"' || ch == '\'' {
			quote := ch
			end := i + 1
			for end < len(toml) {
				if toml[end] == quote {
					break
				}
				if toml[end] == '\\' && end+1 < len(toml) {
					// Skip the backslash and the escaped character
					end += 2
					continue
				}
				end++
			}
			if end < len(toml) {
				end++ // include closing quote
			}
			result.WriteString(stringColor(toml[i:end]))
			i = end
			continue
		}

		// Numbers - sequences of digits, possibly with decimal point or minus
		if (ch >= '0' && ch <= '9') || (ch == '-' && i+1 < len(toml) && toml[i+1] >= '0' && toml[i+1] <= '9') {
			end := i
			if ch == '-' {
				end++
			}
			for end < len(toml) {
				c := toml[end]
				if (c >= '0' && c <= '9') || c == '.' || c == 'e' || c == 'E' {
					end++
				} else if (c == '+' || c == '-') && end > 0 && (toml[end-1] == 'e' || toml[end-1] == 'E') {
					// Only allow + or - immediately after 'e' or 'E' for scientific notation
					end++
				} else {
					break
				}
			}
			result.WriteString(numberColor(toml[i:end]))
			i = end
			continue
		}

		// Identifiers/keys - alphanumeric + underscore + dash
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' {
			end := i
			for end < len(toml) && ((toml[end] >= 'a' && toml[end] <= 'z') ||
				(toml[end] >= 'A' && toml[end] <= 'Z') ||
				(toml[end] >= '0' && toml[end] <= '9') ||
				toml[end] == '_' || toml[end] == '-') {
				end++
			}
			ident := toml[i:end]

			// Check if this is a boolean/null keyword
			switch ident {
			case "true", "false":
				result.WriteString(boolColor(ident))
			default:
				// Check if followed by = or whitespace then = (it's a key)
				j := end
				for j < len(toml) && (toml[j] == ' ' || toml[j] == '\t') {
					j++
				}
				if j < len(toml) && toml[j] == '=' {
					result.WriteString(keyColor(ident))
				} else {
					result.WriteString(ident) // plain text for other identifiers
				}
			}
			i = end
			continue
		}

		// Everything else (whitespace, operators, brackets) - no color
		result.WriteByte(ch)
		i++
	}

	return []byte(result.String())
}
