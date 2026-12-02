package httpapi

import (
	"bytes"
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/database"
	"github.com/benouarets-dev/manduo/api/internal/identity"
	"github.com/benouarets-dev/manduo/api/internal/projects"
)

func (s *server) projectRoutes(mux *http.ServeMux) {
	plan := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanWriteSales, fn))
	}
	track := func(pattern string, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(identity.Role.CanTrack, fn))
	}
	plan("GET /v1/projects", list(projects.List))
	plan("POST /v1/projects", createWith(projects.Create))
	plan("GET /v1/projects/{id}", act(projects.Get))
	plan("POST /v1/external-quotes/{id}/project", createIn(projects.CreateFromQuote))
	plan("POST /v1/projects/{id}/archive", act(projects.Archive(true)))
	plan("POST /v1/projects/{id}/restore", act(projects.Archive(false)))
	plan("POST /v1/projects/{id}/complete", act(setStatus("completed")))
	plan("POST /v1/projects/{id}/reopen", act(setStatus("open")))
	track("GET /v1/projects/{id}/tasks", listIn(projects.ListTasks))
	track("POST /v1/projects/{id}/tasks", createIn(projects.CreateTask))
	track("PUT /v1/projects/{id}/tasks/{item}", func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		var in projects.TaskInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		version, err := ifMatch(c)
		if err != nil {
			return result{}, err
		}
		t, err := projects.UpdateTask(c.ctx, c.tx, c.actor, id, item, version, in)
		return result{status: http.StatusOK, etag: etag(t.Version), body: t}, err
	})
	track("POST /v1/projects/{id}/tasks/{item}/move", func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		var in projects.MoveInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		t, err := projects.MoveTask(c.ctx, c.tx, c.actor, id, item, in)
		return result{status: http.StatusOK, body: t}, err
	})
	track("GET /v1/projects/{id}/board", act(projects.Board))
	plan("POST /v1/projects/{id}/board/columns", createIn(projects.CreateBoardColumn))
	plan("PUT /v1/projects/{id}/board/columns/{item}", func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		var in projects.BoardColumnName
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		out, err := projects.RenameBoardColumn(c.ctx, c.tx, c.actor, id, item, in)
		return result{status: http.StatusOK, body: out}, err
	})
	plan("DELETE /v1/projects/{id}/board/columns/{item}", func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusOK, body: map[string]bool{"ok": true}}, projects.DeleteBoardColumn(c.ctx, c.tx, c.actor, id, item)
	})
	track("GET /v1/members", func(c call) (result, error) {
		var (
			members []projects.Member
			err     error
		)
		if c.req.URL.Query().Get("all") == "1" {
			members, err = projects.AllMembers(c.ctx, c.tx, c.actor)
		} else {
			members, err = projects.Members(c.ctx, c.tx, c.actor)
		}
		return result{status: http.StatusOK, body: map[string]any{"items": members}}, err
	})
	mux.HandleFunc("PUT /v1/members/{id}", s.staff(identity.Role.CanManage, func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in projects.MemberRefInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		m, err := projects.UpdateMemberRef(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: m}, err
	}))
	plan("PUT /v1/projects/{id}", func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		var in projects.UpdateInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		p, err := projects.Update(c.ctx, c.tx, c.actor, id, in)
		return result{status: http.StatusOK, body: p}, err
	})
	track("GET /v1/projects/{id}/times", listIn(projects.ListEntries))
	track("POST /v1/projects/{id}/times", createIn(projects.CreateEntry))
	track("PUT /v1/projects/{id}/times/{item}", func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		version, err := ifMatch(c)
		if err != nil {
			return result{}, err
		}
		var in projects.EntryInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		e, err := projects.UpdateEntry(c.ctx, c.tx, c.actor, id, item, version, in)
		return result{status: http.StatusOK, etag: etag(e.Version), body: e}, err
	})
	track("DELETE /v1/projects/{id}/times/{item}", func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		e, err := projects.DeleteEntry(c.ctx, c.tx, c.actor, id, item)
		return result{status: http.StatusOK, body: e}, err
	})
	track("GET /v1/board", func(c call) (result, error) {
		b, err := projects.ListGlobalBoard(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: b}, err
	})
	track("GET /v1/projects/{id}/milestones", act(projects.ListMilestones))
	plan("POST /v1/projects/{id}/milestones", createIn(projects.CreateMilestone))
	track("POST /v1/projects/{id}/milestones/{item}/toggle", func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		m, err := projects.ToggleMilestone(c.ctx, c.tx, c.actor, id, item)
		return result{status: http.StatusOK, body: m}, err
	})
	plan("DELETE /v1/projects/{id}/milestones/{item}", func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		m, err := projects.DeleteMilestone(c.ctx, c.tx, c.actor, id, item)
		return result{status: http.StatusOK, body: m}, err
	})
	mux.HandleFunc("GET /v1/portal/projects/{id}/milestones", s.portal(anyContact, act(projects.ListMilestones)))
	track("GET /v1/timer", func(c call) (result, error) {
		t, err := projects.GetTimer(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: t}, err
	})
	track("POST /v1/projects/{id}/timer", createIn(projects.StartTimer))
	track("POST /v1/timer/stop", func(c call) (result, error) {
		var in projects.StopTimerInput
		if len(bytes.TrimSpace(c.body)) > 0 {
			if err := decode(c, &in); err != nil {
				return result{}, err
			}
		}
		e, err := projects.StopTimer(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: e}, err
	})

	// Stundensätze und Abrechnung sehen nur, wer auch Rechnungen sieht.
	bill := func(pattern string, write func(identity.Role) bool, fn func(call) (result, error)) {
		mux.HandleFunc(pattern, s.staff(write, readable(fn)))
	}
	bill("GET /v1/rate", nobody, func(c call) (result, error) {
		r, err := projects.TenantRate(c.ctx, c.tx, c.actor)
		return result{status: http.StatusOK, body: r}, err
	})
	bill("PUT /v1/rate", identity.Role.CanManage, func(c call) (result, error) {
		var in projects.RateInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		r, err := projects.SetTenantRate(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusOK, body: r}, err
	})
	bill("GET /v1/customers/{id}/rate", nobody, act(projects.CustomerRate))
	bill("PUT /v1/customers/{id}/rate", identity.Role.CanWriteSales, choose(projects.SetCustomerRate))
	bill("PUT /v1/projects/{id}/rate", identity.Role.CanWriteSales, choose(projects.SetProjectRate))
	bill("GET /v1/projects/{id}/billing", nobody, act(projects.GetBilling))
	bill("POST /v1/projects/{id}/invoice-draft", identity.Role.CanBill, createIn(projects.CreateDraft))
	bill("POST /v1/projects/{id}/invoice-links", identity.Role.CanBill, choose(projects.LinkInvoice))
	bill("DELETE /v1/projects/{id}/invoice-links/{item}", identity.Role.CanBill, func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusOK, body: map[string]bool{"ok": true}}, projects.UnlinkInvoice(c.ctx, c.tx, c.actor, id, item)
	})
	bill("POST /v1/projects/{id}/extra-work", identity.Role.CanBill, createIn(projects.RecordExtraWork))
	bill("POST /v1/projects/{id}/extra-work-invoice-draft", identity.Role.CanBill, createIn(projects.CreateExtraWorkInvoiceDraft))
	bill("POST /v1/projects/{id}/installment-drafts", identity.Role.CanBill, createIn(projects.CreateInstallmentDraft))
	bill("DELETE /v1/projects/{id}/installment-drafts/{item}", identity.Role.CanBill, func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		return result{status: http.StatusOK, body: map[string]bool{"ok": true}}, projects.DeleteInstallmentDraft(c.ctx, c.tx, c.actor, id, item)
	})
	bill("POST /v1/projects/{id}/extra-work/{item}/draft", identity.Role.CanBill, func(c call) (result, error) {
		id, item, err := nested(c)
		if err != nil {
			return result{}, err
		}
		var in projects.ExtraDraftInput
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		draft, err := projects.DraftExtraWork(c.ctx, c.tx, c.actor, id, item, in)
		return result{status: http.StatusOK, body: draft}, err
	})

	mux.HandleFunc("GET /v1/portal/projects", s.portal(anyContact, list(projects.List)))
	mux.HandleFunc("GET /v1/portal/projects/{id}", s.portal(anyContact, act(projects.Get)))
	mux.HandleFunc("GET /v1/portal/projects/{id}/tasks", s.portal(anyContact, listIn(projects.ListTasks)))
	mux.HandleFunc("GET /v1/portal/projects/{id}/times", s.portal(anyContact, listIn(projects.ListCustomerEntries)))
}

func setStatus(status string) func(context.Context, pgx.Tx, database.Actor, uuid.UUID) (projects.Project, error) {
	return func(ctx context.Context, tx pgx.Tx, a database.Actor, id uuid.UUID) (projects.Project, error) {
		return projects.SetStatus(ctx, tx, a, id, status)
	}
}

func nested(c call) (id, item uuid.UUID, err error) {
	if id, err = pathID(c, "id"); err != nil {
		return
	}
	item, err = pathID(c, "item")
	return
}

func createWith[In, Out any](fn func(context.Context, pgx.Tx, database.Actor, In) (Out, error)) func(call) (result, error) {
	return func(c call) (result, error) {
		var in In
		if err := decode(c, &in); err != nil {
			return result{}, err
		}
		body, err := fn(c.ctx, c.tx, c.actor, in)
		return result{status: http.StatusCreated, body: body}, err
	}
}

func createIn[In, Out any](fn func(context.Context, pgx.Tx, database.Actor, uuid.UUID, In) (Out, error)) func(call) (result, error) {
	return func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		return createWith(func(ctx context.Context, tx pgx.Tx, a database.Actor, in In) (Out, error) {
			return fn(ctx, tx, a, id, in)
		})(c)
	}
}

// listIn listet Einträge eines Projekts; ohne Cursor, nur mit page.
func listIn[T any](fn func(context.Context, pgx.Tx, database.Actor, uuid.UUID, database.Paging) (database.List[T], error)) func(call) (result, error) {
	return func(c call) (result, error) {
		id, err := pathID(c, "id")
		if err != nil {
			return result{}, err
		}
		p, err := paging(c)
		if err != nil {
			return result{}, err
		}
		if p.Cursor != nil {
			return result{}, fail(http.StatusBadRequest, "invalid_cursor")
		}
		page, err := fn(c.ctx, c.tx, c.actor, id, p)
		return result{status: http.StatusOK, body: page}, err
	}
}
