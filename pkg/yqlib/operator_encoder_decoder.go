package yqlib

import (
	"bufio"
	"bytes"
	"container/list"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

func configureEncoder(format *Format, indent int) Encoder {

	switch format {
	case JSONFormat:
		prefs := ConfiguredJSONPreferences.Copy()
		prefs.Indent = indent
		prefs.ColorsEnabled = false
		prefs.UnwrapScalar = false
		return NewJSONEncoder(prefs)
	case YamlFormat:
		var prefs = ConfiguredYamlPreferences.Copy()
		prefs.Indent = indent
		prefs.ColorsEnabled = false
		return NewYamlEncoder(prefs)
	case XMLFormat:
		var xmlPrefs = ConfiguredXMLPreferences.Copy()
		xmlPrefs.Indent = indent
		return NewXMLEncoder(xmlPrefs)
	}
	return format.EncoderFactory()
}

func encodeToString(candidate *CandidateNode, prefs encoderPreferences) (string, error) {
	var output bytes.Buffer
	log.Debugf("printing with indent: %v", prefs.indent)

	encoder := configureEncoder(prefs.format, prefs.indent)
	if encoder == nil {
		return "", errors.New("no support for output format")
	}

	printer := NewPrinter(encoder, NewSinglePrinterWriter(bufio.NewWriter(&output)))
	err := printer.PrintResults(candidate.AsList())
	return output.String(), err
}

type encoderPreferences struct {
	format *Format
	indent int
}

const multiDocGroupPrefix = "yqMultiDocGroup:"

func multiDocGroupKey(node *CandidateNode) string {
	return multiDocGroupPrefix + fmt.Sprintf("%p", node)
}

// markMultiDocGroup records, on the given context, that all the nodes decoded
// from a single multi-document string belong to one logical document group, so
// that operators such as to_yaml (and assignment) can re-join them with a
// document separator rather than treating them as unrelated matches.
func markMultiDocGroup(context Context, groupNodes []*CandidateNode) {
	if len(groupNodes) <= 1 {
		return
	}
	group := list.New()
	for _, node := range groupNodes {
		group.PushBack(node)
	}
	for _, node := range groupNodes {
		context.SetVariable(multiDocGroupKey(node), group)
	}
}

// joinMultiDocGroup encodes every node of a decoded document group into a
// single yaml string, joining them with the '---' document separator.
func joinMultiDocGroup(group *list.List, prefs encoderPreferences) (string, error) {
	var docs []string
	for el := group.Front(); el != nil; el = el.Next() {
		node := el.Value.(*CandidateNode)
		encoded, err := encodeToString(node, prefs)
		if err != nil {
			return "", err
		}
		docs = append(docs, encoded)
	}
	return strings.Join(docs, "---\n"), nil
}

// coalesceDecodedGroups collapses runs of matching nodes that were decoded from
// the same multi-document string into a single yaml string node, so that
// operators pairing one left-hand-side node against the right-hand-side matches
// (e.g. assignment) keep every document instead of only the last one.
func coalesceDecodedGroups(rhs Context) (*list.List, error) {
	var results = list.New()
	joined := make(map[*CandidateNode]bool)
	prefs := encoderPreferences{format: YamlFormat, indent: ConfiguredYamlPreferences.Indent}

	for el := rhs.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		if group := rhs.GetVariable(multiDocGroupKey(candidate)); group != nil && group.Len() > 1 {
			front := group.Front().Value.(*CandidateNode)
			if joined[front] {
				continue
			}
			joined[front] = true
			stringValue, err := joinMultiDocGroup(group, prefs)
			if err != nil {
				return nil, err
			}
			results.PushBack(candidate.CreateReplacement(ScalarNode, "!!str", stringValue))
			continue
		}
		results.PushBack(candidate)
	}
	return results, nil
}

/* encodes object as yaml string */
var chomper = regexp.MustCompile("\n+$")

func encodeOperator(_ *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	preferences := expressionNode.Operation.Preferences.(encoderPreferences)
	var results = list.New()

	endWithNewLine := regexp.MustCompile(".*\n$")
	joinedGroups := make(map[*CandidateNode]bool)

	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		// if this candidate came from a multi-document decode, re-join the whole
		// group into a single string (emitted once, at the position of its first
		// matching member) so that all documents are preserved.
		if preferences.format == YamlFormat {
			if group := context.GetVariable(multiDocGroupKey(candidate)); group != nil && group.Len() > 1 {
				front := group.Front().Value.(*CandidateNode)
				if joinedGroups[front] {
					continue
				}
				joinedGroups[front] = true

				stringValue, err := joinMultiDocGroup(group, preferences)
				if err != nil {
					return Context{}, err
				}
				stringValue = applyEncodedNewlineRules(context, candidate, stringValue, preferences, endWithNewLine)
				results.PushBack(candidate.CreateReplacement(ScalarNode, "!!str", stringValue))
				continue
			}
		}

		stringValue, err := encodeToString(candidate, preferences)

		if err != nil {
			return Context{}, err
		}

		stringValue = applyEncodedNewlineRules(context, candidate, stringValue, preferences, endWithNewLine)
		results.PushBack(candidate.CreateReplacement(ScalarNode, "!!str", stringValue))
	}
	return context.ChildContext(results), nil
}

func applyEncodedNewlineRules(context Context, candidate *CandidateNode, stringValue string, preferences encoderPreferences, endWithNewLine *regexp.Regexp) string {
	hasOnlyOneNewLine := regexp.MustCompile("[^\n].*\n$")

	// remove trailing newlines if needed.
	// check if we originally decoded this path, and the original thing had a single line.
	originalList := context.GetVariable("decoded: " + candidate.GetKey())
	if originalList != nil && originalList.Len() > 0 && hasOnlyOneNewLine.MatchString(stringValue) {

		original := originalList.Front().Value.(*CandidateNode)
		// original block did not have a newline at the end, get rid of this one too
		if !endWithNewLine.MatchString(original.Value) {
			stringValue = chomper.ReplaceAllString(stringValue, "")
		}
	}

	// dont print a newline when printing json on a single line.
	if (preferences.format == JSONFormat && preferences.indent == 0) ||
		preferences.format == CSVFormat ||
		preferences.format == TSVFormat {
		stringValue = chomper.ReplaceAllString(stringValue, "")
	}
	return stringValue
}

type decoderPreferences struct {
	format *Format
}

/* takes a string and decodes it back into an object */
func decodeOperator(_ *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {

	preferences := expressionNode.Operation.Preferences.(decoderPreferences)

	decoder := preferences.format.DecoderFactory()
	if decoder == nil {
		return Context{}, errors.New("no support for input format")
	}

	var results = list.New()
	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		context.SetVariable("decoded: "+candidate.GetKey(), candidate.AsList())

		log.Debugf("got: [%v]", candidate.Value)

		err := decoder.Init(strings.NewReader(candidate.Value))
		if err != nil {
			return Context{}, err
		}

		var groupNodes []*CandidateNode
		for {
			node, errorReading := decoder.Decode()
			if errors.Is(errorReading, io.EOF) {
				if len(groupNodes) == 0 {
					// preserve the historical behaviour of erroring on a string
					// that does not decode to any document at all.
					return Context{}, errorReading
				}
				break
			} else if errorReading != nil {
				return Context{}, errorReading
			}
			node.Key = candidate.Key
			node.Parent = candidate.Parent
			groupNodes = append(groupNodes, node)
			results.PushBack(node)
		}

		markMultiDocGroup(context, groupNodes)
	}
	return context.ChildContext(results), nil
}
