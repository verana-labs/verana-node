package types

import (
	"fmt"
	"maps"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Keywords of draft 2020-12 whose value is a subschema, an array of them or an object of them.
var (
	oneSubschemaKeywords   = []string{"additionalProperties", "contains", "contentSchema", "else", "if", "items", "not", "propertyNames", "then", "unevaluatedItems", "unevaluatedProperties"}
	arraySubschemaKeywords = []string{"allOf", "anyOf", "oneOf", "prefixItems"}
	mapSubschemaKeywords   = []string{"$defs", "dependentSchemas", "patternProperties", "properties"}
)

// Keywords that apply a subschema to the same value: with $ref and $dynamicRef, the edges of a loop.
var (
	sameValueOneKeywords   = []string{"else", "if", "not", "then"}
	sameValueArrayKeywords = []string{"allOf", "anyOf", "oneOf"}
	sameValueMapKeywords   = []string{"dependentSchemas"}
)

// deprecatedKeywords are kept by the draft 2020-12 meta-schema as deprecated, with no meaning.
var deprecatedKeywords = []string{"$recursiveAnchor", "$recursiveRef", "definitions", "dependencies"}

type schemaRef struct {
	at    string
	value string
}

// checkSchemaRules refuses a schema that [TR-3] says validates no credential, beyond the draft, the $id and $schema
// below the root and the references outside the document, which ValidateJSONSchema checks first.
func checkSchemaRules(doc map[string]any) error {
	w := documentWalk{anchors: map[string]string{}}
	if err := w.walk(doc, ""); err != nil {
		return err
	}

	subschemas := map[string]any{}
	collectSubschemas(doc, "", subschemas)
	pointers := slices.Sorted(maps.Keys(subschemas))
	targets := map[string]string{}
	for _, ptr := range pointers {
		m, ok := subschemas[ptr].(map[string]any)
		if !ok {
			continue
		}
		for _, k := range deprecatedKeywords {
			if _, ok := m[k]; ok {
				return fmt.Errorf("%s/%s: deprecated in draft 2020-12", ptr, k)
			}
		}
		for _, k := range []string{"$anchor", "$dynamicAnchor"} {
			if name, ok := m[k].(string); ok {
				targets[name] = ptr
			}
		}
	}

	resolve := func(ref string) (string, bool) {
		frag, err := url.PathUnescape(ref[1:])
		if err != nil {
			return "", false
		}
		if frag == "" || strings.HasPrefix(frag, "/") {
			if !validPointer(frag) {
				return "", false
			}
			_, ok := subschemas[frag]
			return frag, ok
		}
		ptr, ok := targets[frag]
		return ptr, ok
	}
	for _, r := range w.refs {
		if _, ok := resolve(r.value); !ok {
			return fmt.Errorf("%s: points to nothing in the schema", r.at)
		}
	}

	edges := map[string][]string{}
	for _, ptr := range pointers {
		m, ok := subschemas[ptr].(map[string]any)
		if !ok {
			continue
		}
		var out []string
		for _, k := range []string{"$dynamicRef", "$ref"} {
			if s, ok := m[k].(string); ok {
				target, _ := resolve(s)
				out = append(out, target)
			}
		}
		for _, k := range sameValueArrayKeywords {
			if a, ok := m[k].([]any); ok {
				for i := range a {
					out = append(out, ptr+"/"+k+"/"+strconv.Itoa(i))
				}
			}
		}
		for _, k := range sameValueMapKeywords {
			if o, ok := m[k].(map[string]any); ok {
				for _, name := range slices.Sorted(maps.Keys(o)) {
					out = append(out, ptr+"/"+k+"/"+escapePointer(name))
				}
			}
		}
		for _, k := range sameValueOneKeywords {
			if _, ok := m[k]; ok {
				out = append(out, ptr+"/"+k)
			}
		}
		edges[ptr] = slices.DeleteFunc(out, func(p string) bool { _, ok := subschemas[p]; return !ok })
	}
	return findLoop(pointers, edges)
}

// findLoop searches the subschemas for one that reaches itself, depth first and without recursion.
func findLoop(pointers []string, edges map[string][]string) error {
	const (
		unseen = iota
		open
		done
	)
	state := map[string]int{}
	type frame struct {
		ptr  string
		next int
	}
	for _, start := range pointers {
		if state[start] != unseen {
			continue
		}
		state[start] = open
		stack := []frame{{ptr: start}}
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			if top.next == len(edges[top.ptr]) {
				state[top.ptr] = done
				stack = stack[:len(stack)-1]
				continue
			}
			next := edges[top.ptr][top.next]
			top.next++
			switch state[next] {
			case open:
				return fmt.Errorf("#%s: loop of references", next)
			case unseen:
				state[next] = open
				stack = append(stack, frame{ptr: next})
			}
		}
	}
	return nil
}

// documentWalk reads every object of the document, at any depth and under any member name, data included.
type documentWalk struct {
	anchors map[string]string
	refs    []schemaRef
}

func (w *documentWalk) walk(v any, ptr string) error {
	switch t := v.(type) {
	case []any:
		for i, e := range t {
			if err := w.walk(e, ptr+"/"+strconv.Itoa(i)); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(t)) {
			at := ptr + "/" + escapePointer(k)
			switch val := t[k].(type) {
			case string:
				switch k {
				case "pattern":
					if err := checkRegexp(val); err != nil {
						return fmt.Errorf("%s: %w", at, err)
					}
				case "$anchor", "$dynamicAnchor":
					if other, ok := w.anchors[val]; ok && other != ptr {
						return fmt.Errorf("%s: anchor name also given at %s", at, other)
					}
					w.anchors[val] = ptr
				case "$ref", "$dynamicRef", "$recursiveRef":
					w.refs = append(w.refs, schemaRef{at: at, value: val})
				}
			case float64:
				if k == "multipleOf" && val != math.Trunc(val) {
					return fmt.Errorf("%s: multipleOf is not an integer", at)
				}
			case map[string]any:
				if k == "patternProperties" {
					for _, re := range slices.Sorted(maps.Keys(val)) {
						if err := checkRegexp(re); err != nil {
							return fmt.Errorf("%s/%s: %w", at, escapePointer(re), err)
						}
					}
				}
			}
			if err := w.walk(t[k], at); err != nil {
				return err
			}
		}
	}
	return nil
}

// collectSubschemas indexes the subschemas of draft 2020-12 by JSON Pointer: none inside a data value or under a
// member the draft does not define.
func collectSubschemas(v any, ptr string, out map[string]any) {
	out[ptr] = v
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	for _, k := range oneSubschemaKeywords {
		if s, ok := m[k]; ok && isSchema(s) {
			collectSubschemas(s, ptr+"/"+k, out)
		}
	}
	for _, k := range arraySubschemaKeywords {
		if a, ok := m[k].([]any); ok {
			for i, s := range a {
				if isSchema(s) {
					collectSubschemas(s, ptr+"/"+k+"/"+strconv.Itoa(i), out)
				}
			}
		}
	}
	for _, k := range mapSubschemaKeywords {
		if o, ok := m[k].(map[string]any); ok {
			for name, s := range o {
				if isSchema(s) {
					collectSubschemas(s, ptr+"/"+escapePointer(k)+"/"+escapePointer(name), out)
				}
			}
		}
	}
}

func isSchema(v any) bool {
	switch v.(type) {
	case map[string]any, bool:
		return true
	}
	return false
}

func escapePointer(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

// validPointer refuses a ~ that does not start ~0 or ~1: a valid pointer is its own canonical form.
func validPointer(p string) bool {
	for i := 0; i < len(p); i++ {
		if p[i] == '~' && (i+1 == len(p) || (p[i+1] != '0' && p[i+1] != '1')) {
			return false
		}
	}
	return true
}
