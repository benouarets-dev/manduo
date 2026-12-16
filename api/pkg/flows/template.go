package flows

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Scope ist der Datenraum, aus dem Ausdrücke lesen: trigger, vars, steps, run und now.
type Scope map[string]any

func (st *State) scope(env Env, now string) Scope {
	steps := make(map[string]any, len(st.Steps))
	for id, r := range st.Steps {
		steps[id] = r.Output
	}
	return Scope{
		"trigger": st.Input,
		"vars":    st.Vars,
		"steps":   steps,
		"run":     map[string]any{"id": env.RunID, "flowId": env.FlowID, "startedAt": st.StartedAt},
		"now":     now,
	}
}

// Lookup liest einen Pfad wie "trigger.items.0.name". Fehlende Pfade ergeben nil.
func (s Scope) Lookup(path string) any {
	var cur any = map[string]any(s)
	for part := range strings.SplitSeq(strings.TrimSpace(path), ".") {
		switch v := normalize(cur).(type) {
		case map[string]any:
			cur = v[part]
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(v) {
				return nil
			}
			cur = v[i]
		default:
			return nil
		}
	}
	return cur
}

// normalize bringt beliebige Werte über JSON in die Form map[string]any/[]any/float64/….
func normalize(v any) any {
	switch v.(type) {
	case nil, string, bool, float64, map[string]any, []any:
		return v
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

type expr struct {
	path    string
	filters []filter
}

type filter struct {
	name string
	arg  any
}

const (
	openTag  = "{{"
	closeTag = "}}"
)

// HasExpr meldet, ob s mindestens einen Ausdruck enthält.
func HasExpr(s string) bool { return strings.Contains(s, openTag) }

func parseExpr(src string) (expr, error) {
	parts := splitFilters(src)
	e := expr{path: strings.TrimSpace(parts[0])}
	if e.path == "" {
		return e, fmt.Errorf("leerer Ausdruck")
	}
	for _, p := range parts[1:] {
		name, arg, hasArg := strings.Cut(strings.TrimSpace(p), ":")
		f := filter{name: strings.TrimSpace(name)}
		if hasArg {
			arg = strings.TrimSpace(arg)
			if arg == "" {
				return e, fmt.Errorf("Filter %q ohne Wert", f.name)
			}
			if err := json.Unmarshal([]byte(arg), &f.arg); err != nil {
				// Ohne gültiges JSON ist das Argument ein Pfad.
				f.arg = pathArg(arg)
			}
		}
		switch f.name {
		case "default", "upper", "lower", "trim", "json", "string", "number", "join", "length", "first":
		default:
			return e, fmt.Errorf("unbekannter Filter %q", f.name)
		}
		e.filters = append(e.filters, f)
	}
	return e, nil
}

type pathArg string

// splitFilters teilt an | außerhalb von Anführungszeichen.
func splitFilters(s string) []string {
	var out []string
	var b strings.Builder
	quoted := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && quoted && i+1 < len(s):
			b.WriteByte(c)
			i++
			b.WriteByte(s[i])
			continue
		case c == '"':
			quoted = !quoted
		case c == '|' && !quoted:
			out = append(out, b.String())
			b.Reset()
			continue
		}
		b.WriteByte(c)
	}
	return append(out, b.String())
}

func (e expr) eval(s Scope) any {
	v := s.Lookup(e.path)
	for _, f := range e.filters {
		arg := f.arg
		if p, ok := arg.(pathArg); ok {
			arg = s.Lookup(string(p))
		}
		switch f.name {
		case "default":
			if v == nil || v == "" {
				v = arg
			}
		case "upper":
			v = strings.ToUpper(Stringify(v))
		case "lower":
			v = strings.ToLower(Stringify(v))
		case "trim":
			v = strings.TrimSpace(Stringify(v))
		case "string":
			v = Stringify(v)
		case "json":
			raw, _ := json.Marshal(v)
			v = string(raw)
		case "number":
			n, ok := toNumber(v)
			if ok {
				v = n
			} else {
				v = nil
			}
		case "join":
			sep := ", "
			if a, ok := arg.(string); ok {
				sep = a
			}
			if list, ok := normalize(v).([]any); ok {
				items := make([]string, len(list))
				for i, it := range list {
					items[i] = Stringify(it)
				}
				v = strings.Join(items, sep)
			}
		case "length":
			switch t := normalize(v).(type) {
			case []any:
				v = float64(len(t))
			case map[string]any:
				v = float64(len(t))
			case string:
				v = float64(len([]rune(t)))
			default:
				v = float64(0)
			}
		case "first":
			if list, ok := normalize(v).([]any); ok && len(list) > 0 {
				v = list[0]
			} else {
				v = nil
			}
		}
	}
	return v
}

// Stringify wandelt Werte für Textausgaben um; Maps und Listen werden JSON.
func Stringify(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case bool:
		return strconv.FormatBool(t)
	case time.Time:
		return t.UTC().Format(time.RFC3339)
	case fmt.Stringer:
		return t.String()
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	if s, ok := normalize(v).(string); ok {
		return s
	}
	return string(raw)
}

type segment struct {
	text string
	expr *expr
}

func parseTemplate(s string) ([]segment, error) {
	var segs []segment
	for {
		start := strings.Index(s, openTag)
		if start < 0 {
			if s != "" {
				segs = append(segs, segment{text: s})
			}
			return segs, nil
		}
		end := strings.Index(s[start:], closeTag)
		if end < 0 {
			return nil, fmt.Errorf("Ausdruck ohne schließendes }}")
		}
		if start > 0 {
			segs = append(segs, segment{text: s[:start]})
		}
		e, err := parseExpr(s[start+len(openTag) : start+end])
		if err != nil {
			return nil, err
		}
		segs = append(segs, segment{expr: &e})
		s = s[start+end+len(closeTag):]
	}
}

// CheckTemplate prüft die Syntax aller Ausdrücke in s.
func CheckTemplate(s string) error {
	_, err := parseTemplate(s)
	return err
}

// Render löst Ausdrücke in s auf. Besteht s aus genau einem Ausdruck, bleibt der Typ des
// Werts erhalten (Zahl, Objekt, Liste); sonst entsteht Text.
func Render(s string, scope Scope) (any, error) {
	if !HasExpr(s) {
		return s, nil
	}
	segs, err := parseTemplate(s)
	if err != nil {
		return nil, err
	}
	if len(segs) == 1 && segs[0].expr != nil {
		return segs[0].expr.eval(scope), nil
	}
	var b strings.Builder
	for _, seg := range segs {
		if seg.expr == nil {
			b.WriteString(seg.text)
			continue
		}
		b.WriteString(Stringify(seg.expr.eval(scope)))
	}
	return b.String(), nil
}

// Resolve löst Ausdrücke rekursiv in Strings, Maps und Listen auf.
func Resolve(v any, scope Scope) (any, error) {
	switch t := v.(type) {
	case string:
		return Render(t, scope)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			r, err := Resolve(val, scope)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
			out[k] = r
		}
		return out, nil
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			r, err := Resolve(val, scope)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	}
	return v, nil
}

func checkValue(v any) error {
	switch t := v.(type) {
	case string:
		return CheckTemplate(t)
	case map[string]any:
		for k, val := range t {
			if err := checkValue(val); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
		}
	case []any:
		for _, val := range t {
			if err := checkValue(val); err != nil {
				return err
			}
		}
	}
	return nil
}
