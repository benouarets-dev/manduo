package flows

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Limits begrenzen Definitionen, damit Editoren und Speicher berechenbar bleiben.
const (
	MaxSteps = 100
	MaxDepth = 5
)

var stepIDPattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,39}$`)

// ValidationError sammelt Fehler je Pfad, etwa "steps.ticket.params.subject".
type ValidationError map[string]string

func (v ValidationError) Error() string {
	parts := make([]string, 0, len(v))
	for k, msg := range v {
		parts = append(parts, k+": "+msg)
	}
	return strings.Join(parts, "; ")
}

// Validate prüft einen Flow gegen das Registry.
func (r *Registry) Validate(f Flow) error {
	v := ValidationError{}
	if strings.TrimSpace(f.Name) == "" || len([]rune(f.Name)) > 120 {
		v["name"] = "Name erforderlich (max. 120 Zeichen)."
	}
	switch f.Trigger.Type {
	case TriggerEvent:
		if !r.HasEvent(f.Trigger.Event) {
			v["trigger.event"] = "Unbekanntes Ereignis."
		}
	case TriggerSchedule:
		if _, err := ParseSchedule(f.Trigger.Schedule); err != nil {
			v["trigger.schedule"] = err.Error()
		}
		if f.Trigger.Timezone != "" {
			if _, err := time.LoadLocation(f.Trigger.Timezone); err != nil {
				v["trigger.timezone"] = "Unbekannte Zeitzone."
			}
		}
	case TriggerWebhook, TriggerManual:
	default:
		v["trigger.type"] = "Unbekannter Auslöser."
	}
	if err := checkCondition(f.Trigger.Filter, 0); err != nil {
		v["trigger.filter"] = err.Error()
	}
	ids := map[string]bool{}
	count := 0
	r.validateSteps(f.Steps, "steps", 1, ids, &count, v)
	if count > MaxSteps {
		v["steps"] = fmt.Sprintf("Höchstens %d Schritte.", MaxSteps)
	}
	if len(v) > 0 {
		return v
	}
	return nil
}

func (r *Registry) validateSteps(steps []Step, path string, depth int, ids map[string]bool, count *int, v ValidationError) {
	if depth > MaxDepth {
		v[path] = fmt.Sprintf("Höchstens %d Ebenen.", MaxDepth)
		return
	}
	for i := range steps {
		s := &steps[i]
		*count++
		p := fmt.Sprintf("%s.%d", path, i)
		if !stepIDPattern.MatchString(s.ID) {
			v[p+".id"] = "ID aus Buchstaben, Ziffern und _ (max. 40)."
		} else if ids[s.ID] {
			v[p+".id"] = "ID doppelt vergeben."
		}
		ids[s.ID] = true
		action, ok := r.Action(s.Type)
		if !ok {
			v[p+".type"] = "Unbekannter Schritt."
			continue
		}
		if err := checkValue(map[string]any(s.Params)); err != nil {
			v[p+".params"] = err.Error()
		}
		switch s.Type {
		case "if", "filter":
			if s.When == nil {
				v[p+".when"] = "Bedingung erforderlich."
			} else if err := checkCondition(s.When, 0); err != nil {
				v[p+".when"] = err.Error()
			}
			if s.Type == "if" {
				r.validateSteps(s.Then, p+".then", depth+1, ids, count, v)
				r.validateSteps(s.Else, p+".else", depth+1, ids, count, v)
			}
		case "delay":
			if isEmpty(s.Params["amount"]) && isEmpty(s.Params["until"]) {
				v[p+".params.amount"] = "Dauer oder Zeitpunkt angeben."
			}
		}
		if s.Type != "if" && (len(s.Then) > 0 || len(s.Else) > 0) {
			v[p+".then"] = "Nur „Wenn … dann“ hat Zweige."
		}
		for _, spec := range action.Params {
			if spec.Required && spec.Default == nil && isEmpty(normalize(s.Params[spec.Key])) {
				v[p+".params."+spec.Key] = spec.Label + " fehlt."
			}
			if spec.Type == ParamSelect && len(spec.Options) > 0 {
				if raw, ok := s.Params[spec.Key].(string); ok && raw != "" && !HasExpr(raw) && !hasOption(spec.Options, raw) {
					v[p+".params."+spec.Key] = "Ungültige Auswahl."
				}
			}
		}
	}
}

func hasOption(options []Option, value string) bool {
	for _, o := range options {
		if o.Value == value {
			return true
		}
	}
	return false
}

// AsValidation gibt die Feldfehler zurück, falls err ein ValidationError ist.
func AsValidation(err error) (ValidationError, bool) {
	var v ValidationError
	ok := errors.As(err, &v)
	return v, ok
}
