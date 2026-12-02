package collab

import (
	"context"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benouarets-dev/manduo/api/internal/customers"
	"github.com/benouarets-dev/manduo/api/internal/database"
)

const MaxChatFiles = 10

type MessageFile struct {
	Name    string
	Content []byte
}

func messageAttachments(ctx context.Context, tx pgx.Tx, a database.Actor, customer uuid.UUID, project, ticket *uuid.UUID, in MessageInput) error {
	if len(in.Files) == 0 {
		return nil
	}
	// Das Ticket oder Projekt ist bereits gesperrt. Eine zusätzliche exklusive
	// Kundensperre könnte mit normalen Dokumentuploads die Sperrreihenfolge umkehren.
	c, err := customers.Get(ctx, tx, a, customer)
	if err != nil {
		return err
	}
	if c.ArchivedAt != nil {
		return customers.ErrArchived
	}
	cid := customer
	document := DocumentInput{CustomerID: &cid, ProjectID: project, TicketID: ticket, Folder: "Projekte", Visibility: "customer"}
	if ticket != nil {
		document.Folder = "Tickets"
	}
	if in.Internal {
		document.Visibility = "internal"
	}
	for _, file := range in.Files {
		document.Name = path.Base(strings.ReplaceAll(file.Name, `\`, "/"))
		if err := document.validate(a, "internal"); err != nil {
			return customers.ValidationError{"file": "Ein Dateiname ist zu lang oder ungültig."}
		}
		id, err := insertDocument(ctx, tx, a, "document", document, file.Name, file.Content)
		if err != nil {
			return err
		}
		if err := database.Audit(ctx, tx, a, "document.created", "document", id); err != nil {
			return err
		}
	}
	return nil
}
