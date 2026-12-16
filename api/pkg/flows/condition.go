package flows

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Operators sind die Vergleichsoperatoren für Bedingungen.
var Operators = []string{
	"eq", "ne", "gt", "gte", "lt", "lte",
	"contains", "not_contains", "starts_with", "ends_with",
	"in", "not_in", "exists", "not_exists", "empty", "not_empty", "matches",
}

const maxConditionDepth = 8

func checkCondition(c *Condition, depth int) error {
	if c == nil {
		return nil
	}
	if depth > maxConditionDepth {
		return fmt.Errorf("Bedingung zu tief verschachtelt")
	}
	groups := 0
	if len(c.All) > 0 {
		groups++
	}
	if len(c.Any) > 0 {
		groups++
	}
	if c.Not != nil {
		groups++
	}
	if groups > 0 {
		if groups > 1 || c.Op != "" {
			return fmt.Errorf("eine Bedingung ist entweder Gruppe oder Vergleich")
		}
		for i := range c.All {
			if err := checkCondition(&c.All[i], depth+1); err != nil {
				return err
			}
		}
		for i := range c.Any {
			if err := checkCondition(&c.Any[i], depth+1); err != nil {
				return err
			}
		}
		return checkCondition(c.Not, depth+1)
	}
	if !slices.Contains(Operators, c.Op) {
		return fmt.Errorf("unbekannter Operator %q", c.Op)
	}
	if err := checkValue(c.Left); err != nil {
		return err
	}
	if c.Op == "matches" {
		if pattern, ok := c.Right.(string); ok && !HasExpr(pattern) {
			if _, err := regexp.Compile(pattern); err != nil {
				return fmt.Errorf("ungültiges Muster: %w", err)
			}
		}
	}
	return checkValue(c.Right)
}

// Evaluate prüft eine Bedingung. Eine leere Bedingung ist erfüllt.
func Evaluate(c *Condition, scope Scope) (bool, error) {
	if c == nil {
		return true, nil
	}
	switch {
	case len(c.All) > 0:
		for i := range c.All {
			ok, err := Evaluate(&c.All[i], scope)
			if err != nil || !ok {
				return false, err
			}
		}
		return true, nil
	case len(c.Any) > 0:
		for i := range c.Any {
			ok, err := Evaluate(&c.Any[i], scope)
			if err != nil || ok {
				return ok, err
			}
		}
		return false, nil
	case c.Not != nil:
		ok, err := Evaluate(c.Not, scope)
		return !ok, err
	case c.Op == "":
		return true, nil
	}
	left, err := Resolve(c.Left, scope)
	if err != nil {
		return false, err
	}
	right, err := Resolve(c.Right, scope)
	if err != nil {
		return false, err
	}
	return compare(normalize(left), c.Op, normalize(right))
}

func toNumber(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}

func toTime(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func isEmpty(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(t) == ""
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return false
}

func equal(a, b any) bool {
	if an, ok := toNumber(a); ok {
		if bn, ok := toNumber(b); ok {
			return an == bn
		}
	}
	if ab, ok := a.(bool); ok {
		if bs, ok := b.(string); ok {
			return strconv.FormatBool(ab) == strings.ToLower(bs)
		}
	}
	if bb, ok := b.(bool); ok {
		if as, ok := a.(string); ok {
			return strconv.FormatBool(bb) == strings.ToLower(as)
		}
	}
	return Stringify(a) == Stringify(b)
}

func order(a, b any) (int, bool) {
	if an, ok := toNumber(a); ok {
		if bn, ok := toNumber(b); ok {
			switch {
			case an < bn:
				return -1, true
			case an > bn:
				return 1, true
			}
			return 0, true
		}
	}
	if at, ok := toTime(a); ok {
		if bt, ok := toTime(b); ok {
			return at.Compare(bt), true
		}
	}
	as, aok := a.(string)
	bs, bok := b.(string)
	if aok && bok {
		return strings.Compare(as, bs), true
	}
	return 0, false
}

func list(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case string:
		var out []any
		for p := range strings.SplitSeq(t, ",") {
			out = append(out, strings.TrimSpace(p))
		}
		return out
	}
	return []any{v}
}

func compare(left any, op string, right any) (bool, error) {
	switch op {
	case "eq":
		return equal(left, right), nil
	case "ne":
		return !equal(left, right), nil
	case "gt", "gte", "lt", "lte":
		c, ok := order(left, right)
		if !ok {
			return false, nil
		}
		switch op {
		case "gt":
			return c > 0, nil
		case "gte":
			return c >= 0, nil
		case "lt":
			return c < 0, nil
		}
		return c <= 0, nil
	case "contains", "not_contains":
		var found bool
		if items, ok := left.([]any); ok {
			found = slices.ContainsFunc(items, func(it any) bool { return equal(it, right) })
		} else {
			found = strings.Contains(strings.ToLower(Stringify(left)), strings.ToLower(Stringify(right)))
		}
		return found == (op == "contains"), nil
	case "starts_with":
		return strings.HasPrefix(strings.ToLower(Stringify(left)), strings.ToLower(Stringify(right))), nil
	case "ends_with":
		return strings.HasSuffix(strings.ToLower(Stringify(left)), strings.ToLower(Stringify(right))), nil
	case "in", "not_in":
		found := slices.ContainsFunc(list(right), func(it any) bool { return equal(left, it) })
		return found == (op == "in"), nil
	case "exists":
		return left != nil, nil
	case "not_exists":
		return left == nil, nil
	case "empty":
		return isEmpty(left), nil
	case "not_empty":
		return !isEmpty(left), nil
	case "matches":
		re, err := regexp.Compile(Stringify(right))
		if err != nil {
			return false, fmt.Errorf("ungültiges Muster: %w", err)
		}
		return re.MatchString(Stringify(left)), nil
	}
	return false, fmt.Errorf("unbekannter Operator %q", op)
}
