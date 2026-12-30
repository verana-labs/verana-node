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

// path is a place in the document, a JSON Pointer built only when it is read; the root is nil.
type path struct {
	up   *path
	step string
}

func (p *path) String() string {
	var steps []string
	for ; p != nil; p = p.up {
		steps = append(steps, p.step)
	}
	if len(steps) == 0 {
		return ""
	}
	slices.Reverse(steps)
	return "/" + strings.Join(steps, "/")
}

type schemaRef struct {
	at    *path
	value string
}

// checkSchemaRules refuses a schema that [TR-3] says validates no credential, beyond the draft, the $id and $schema
// below the root and the references outside the document, which ValidateJSONSchema checks first.
func checkSchemaRules(doc map[string]any) error {
	w := documentWalk{anchors: map[string]*path{}}
	if err := w.walk(doc, nil); err != nil {
		return err
	}

	root := collectSubschemas(doc, nil)
	subschemas := root.appendAll(nil)
	targets := map[string]*subschema{}
	for _, s := range subschemas {
		m, ok := s.value.(map[string]any)
		if !ok {
			continue
		}
		for _, k := range deprecatedKeywords {
			if _, ok := m[k]; ok {
				return fmt.Errorf("%s/%s: deprecated in draft 2020-12", s.at, k)
			}
		}
		for _, k := range []string{"$anchor", "$dynamicAnchor"} {
			if name, ok := m[k].(string); ok {
				targets[name] = s
			}
		}
	}

	resolve := func(ref string) *subschema {
		frag, err := url.PathUnescape(ref[1:])
		if err != nil {
			return nil
		}
		if frag == "" || strings.HasPrefix(frag, "/") {
			if !validPointer(frag) {
				return nil
			}
			return root.lookup(frag)
		}
		return targets[frag]
	}
	for _, r := range w.refs {
		if resolve(r.value) == nil {
			return fmt.Errorf("%s: points to nothing in the schema", r.at)
		}
	}

	for _, s := range subschemas {
		m, ok := s.value.(map[string]any)
		if !ok {
			continue
		}
		var out []*subschema
		for _, k := range []string{"$dynamicRef", "$ref"} {
			if ref, ok := m[k].(string); ok {
				out = append(out, resolve(ref))
			}
		}
		for _, k := range sameValueArrayKeywords {
			if a, ok := m[k].([]any); ok {
				for i := range a {
					out = append(out, s.children[k+"/"+strconv.Itoa(i)])
				}
			}
		}
		for _, k := range sameValueMapKeywords {
			if o, ok := m[k].(map[string]any); ok {
				for _, name := range slices.Sorted(maps.Keys(o)) {
					out = append(out, s.children[k+"/"+escapePointer(name)])
				}
			}
		}
		for _, k := range sameValueOneKeywords {
			if _, ok := m[k]; ok {
				out = append(out, s.children[k])
			}
		}
		s.edges = slices.DeleteFunc(out, func(t *subschema) bool { return t == nil })
	}
	return findLoop(subschemas)
}

// findLoop searches the subschemas for one that reaches itself, depth first and without recursion.
func findLoop(subschemas []*subschema) error {
	const (
		unseen = iota
		open
		done
	)
	type frame struct {
		s    *subschema
		next int
	}
	for _, start := range subschemas {
		if start.state != unseen {
			continue
		}
		start.state = open
		stack := []frame{{s: start}}
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			if top.next == len(top.s.edges) {
				top.s.state = done
				stack = stack[:len(stack)-1]
				continue
			}
			next := top.s.edges[top.next]
			top.next++
			switch next.state {
			case open:
				return fmt.Errorf("#%s: loop of references", next.at)
			case unseen:
				next.state = open
				stack = append(stack, frame{s: next})
			}
		}
	}
	return nil
}

// documentWalk reads every object of the document, at any depth and under any member name, data included.
type documentWalk struct {
	anchors map[string]*path
	refs    []schemaRef
}

func (w *documentWalk) walk(v any, ptr *path) error {
	switch t := v.(type) {
	case []any:
		for i, e := range t {
			if err := w.walk(e, &path{ptr, strconv.Itoa(i)}); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(t)) {
			at := &path{ptr, escapePointer(k)}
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

// subschema is a subschema of draft 2020-12; a child is under its keyword, or its keyword and index or name.
type subschema struct {
	at       *path
	value    any
	children map[string]*subschema
	edges    []*subschema
	state    int
}

// collectSubschemas builds the tree of subschemas: none inside a data value or under a member the draft does not define.
func collectSubschemas(v any, at *path) *subschema {
	n := &subschema{at: at, value: v}
	m, ok := v.(map[string]any)
	if !ok {
		return n
	}
	n.children = map[string]*subschema{}
	add := func(step string, s any) {
		if isSchema(s) {
			n.children[step] = collectSubschemas(s, &path{at, step})
		}
	}
	for _, k := range oneSubschemaKeywords {
		if s, ok := m[k]; ok {
			add(k, s)
		}
	}
	for _, k := range arraySubschemaKeywords {
		if a, ok := m[k].([]any); ok {
			for i, s := range a {
				add(k+"/"+strconv.Itoa(i), s)
			}
		}
	}
	for _, k := range mapSubschemaKeywords {
		if o, ok := m[k].(map[string]any); ok {
			for name, s := range o {
				add(k+"/"+escapePointer(name), s)
			}
		}
	}
	return n
}

// appendAll appends s and the subschemas below it, in one order so that the first error is always the same.
func (s *subschema) appendAll(out []*subschema) []*subschema {
	out = append(out, s)
	for _, step := range slices.Sorted(maps.Keys(s.children)) {
		out = s.children[step].appendAll(out)
	}
	return out
}

// lookup returns the subschema at a JSON Pointer, or nil.
func (s *subschema) lookup(ptr string) *subschema {
	next := func(from int) int {
		if i := strings.IndexByte(ptr[from:], '/'); i >= 0 {
			return from + i
		}
		return len(ptr)
	}
	for s != nil && ptr != "" {
		end := next(1)
		if k := ptr[1:end]; slices.Contains(arraySubschemaKeywords, k) || slices.Contains(mapSubschemaKeywords, k) {
			if end == len(ptr) {
				return nil
			}
			end = next(end + 1)
		}
		s, ptr = s.children[ptr[1:end]], ptr[end:]
	}
	return s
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
