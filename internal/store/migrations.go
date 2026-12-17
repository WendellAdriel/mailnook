package store

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// migrations builds Mailnook's schema. They are embedded in the binary and run
// every time a database opens.
var migrations = []db.Migration{
	{Name: "2026_12_16_000001_create_messages_table", Run: createMessagesTable},
	{Name: "2026_12_16_000002_create_attachments_table", Run: createAttachmentsTable},
}

func createMessagesTable(ctx context.Context) error {
	return schema.Create(ctx, "messages", func(table *schema.Blueprint) {
		table.ID()
		table.String("inbox")
		table.Text("sender")
		table.Text("recipients")
		table.Text("subject")
		// search holds the lowercase names and addresses that List matches.
		table.Text("search")
		table.Timestamp("sent_at").Nullable()
		table.Timestamp("received_at")
		table.Integer("size")
		table.LongText("text")
		table.LongText("html")
		table.Text("headers")
		table.Binary("raw")
		table.Boolean("read").Default(false)
		table.Index("inbox", "id")
	})
}

func createAttachmentsTable(ctx context.Context) error {
	return schema.Create(ctx, "attachments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("message_id").Constrained().CascadeOnDelete()
		table.String("filename")
		table.String("content_type")
		table.String("content_id")
		table.Binary("content")
	})
}
