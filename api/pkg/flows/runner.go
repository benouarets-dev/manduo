package flows

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"time"
)

// ErrNoWork meldet, dass gerade kein Lauf fällig ist.
var ErrNoWork = errors.New("flows: no work")

// Job ist ein beanspruchter Lauf.
type Job struct {
	RunID string
	Flow  Flow
	State State
	Env   Env
	// Lease identifiziert die Beanspruchung, damit nur ein Worker speichert.
	Lease string
}

// Store ist die Persistenz der einbettenden Anwendung.
type Store interface {
	// Claim beansprucht den nächsten fälligen Lauf oder liefert ErrNoWork.
	Claim(ctx context.Context, now time.Time) (*Job, error)
	// Execute führt fn in einer Arbeitseinheit der Anwendung aus (zum Beispiel einer
	// Datenbanktransaktion, die Aktionen über ctx finden) und speichert den zurückgegebenen
	// Zustand in derselben Einheit. Liefert fn einen Fehler, wird nichts gespeichert.
	Execute(ctx context.Context, job *Job, fn func(ctx context.Context) (State, error)) error
}

// Releaser ist optional: Runner gibt einen Lauf nach der Bearbeitung frei.
type Releaser interface {
	Release(ctx context.Context, job *Job) error
}

// Runner arbeitet fällige Läufe aus einem Store ab.
type Runner struct {
	Engine *Engine
	Store  Store
	Log    *slog.Logger
	// MaxStepsPerClaim begrenzt Schritte je Beanspruchung (Standard 50), damit lange Läufe
	// andere nicht blockieren.
	MaxStepsPerClaim int
	// Interval ist die Pause, wenn nichts zu tun ist (Standard 2 s).
	Interval time.Duration
}

// Once bearbeitet höchstens einen Lauf und meldet, ob es Arbeit gab.
func (r *Runner) Once(ctx context.Context) (bool, error) {
	job, err := r.Store.Claim(ctx, r.Engine.now())
	if errors.Is(err, ErrNoWork) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if rel, ok := r.Store.(Releaser); ok {
		defer func() { _ = rel.Release(context.WithoutCancel(ctx), job) }()
	}
	limit := r.MaxStepsPerClaim
	if limit <= 0 {
		limit = 50
	}
	for i := 0; i < limit && !job.State.Status.Done() && r.Engine.Ready(&job.State); i++ {
		if err := ctx.Err(); err != nil {
			return true, err
		}
		var next State
		err := r.Store.Execute(ctx, job, func(ctx context.Context) (State, error) {
			next = clone(job.State)
			if err := r.Engine.Step(ctx, job.Flow, &next, job.Env); err != nil {
				return State{}, err
			}
			return next, nil
		})
		if err != nil {
			return true, err
		}
		job.State = next
	}
	return true, nil
}

// Run arbeitet, bis ctx endet.
func (r *Runner) Run(ctx context.Context) {
	interval := r.Interval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	for ctx.Err() == nil {
		worked, err := r.Once(ctx)
		if err != nil && ctx.Err() == nil && r.Log != nil {
			r.Log.Error("flows runner", "error", err)
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(interval):
		}
	}
}

// clone kopiert die veränderlichen Teile, damit ein fehlgeschlagener Schritt den
// gespeicherten Zustand nicht verändert.
func clone(st State) State {
	out := st
	out.Vars = make(map[string]any, len(st.Vars))
	for k, v := range st.Vars {
		out.Vars[k] = v
	}
	out.Steps = make(map[string]StepResult, len(st.Steps))
	for k, v := range st.Steps {
		out.Steps[k] = v
	}
	out.Cursor = append([]Pos(nil), st.Cursor...)
	out.Log = append([]LogEntry(nil), st.Log...)
	return out
}

// MemoryStore hält Flows und Läufe im Speicher. Für Tests und Einbettungen ohne Datenbank.
type MemoryStore struct {
	mu     sync.Mutex
	engine *Engine
	flows  map[string]Flow
	runs   map[string]*memRun
	order  []string
	seq    int
}

type memRun struct {
	flowID string
	state  State
	env    Env
	leased bool
}

// NewMemoryStore erzeugt einen leeren Speicher.
func NewMemoryStore(e *Engine) *MemoryStore {
	return &MemoryStore{engine: e, flows: map[string]Flow{}, runs: map[string]*memRun{}}
}

// SaveFlow legt einen Flow ab, nachdem er geprüft wurde.
func (m *MemoryStore) SaveFlow(f Flow) error {
	if err := m.engine.Registry.Validate(f); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.flows[f.ID] = f
	return nil
}

// Emit startet alle Flows, deren Ereignis-Auslöser passt, und liefert die Lauf-IDs.
func (m *MemoryStore) Emit(event string, input map[string]any) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var ids []string
	for _, f := range m.flows {
		if Matches(f.Trigger, event) {
			ids = append(ids, m.start(f, input, Env{}))
		}
	}
	return ids
}

// Start startet einen Flow direkt (manuell, Webhook oder Zeitplan).
func (m *MemoryStore) Start(flowID string, input map[string]any, env Env) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.flows[flowID]
	if !ok {
		return "", errors.New("flows: unbekannter Flow")
	}
	return m.start(f, input, env), nil
}

func (m *MemoryStore) start(f Flow, input map[string]any, env Env) string {
	m.seq++
	id := f.ID + "-" + time.Now().UTC().Format("20060102150405") + "-" + itoa(m.seq)
	env.RunID, env.FlowID = id, f.ID
	m.runs[id] = &memRun{flowID: f.ID, state: m.engine.Start(f, input, env), env: env}
	m.order = append(m.order, id)
	return id
}

func itoa(i int) string { return strconv.Itoa(i) }

// State liefert den aktuellen Zustand eines Laufs.
func (m *MemoryStore) State(runID string) (State, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[runID]
	if !ok {
		return State{}, false
	}
	return r.state, true
}

func (m *MemoryStore) Claim(_ context.Context, _ time.Time) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range m.order {
		r := m.runs[id]
		if r.leased || r.state.Status.Done() || !m.engine.Ready(&r.state) {
			continue
		}
		r.leased = true
		return &Job{RunID: id, Flow: m.flows[r.flowID], State: clone(r.state), Env: r.env, Lease: id}, nil
	}
	return nil, ErrNoWork
}

func (m *MemoryStore) Execute(ctx context.Context, job *Job, fn func(context.Context) (State, error)) error {
	st, err := fn(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.runs[job.RunID]
	if err == nil {
		r.state = st
	}
	return err
}

func (m *MemoryStore) Release(_ context.Context, job *Job) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs[job.RunID].leased = false
	return nil
}
