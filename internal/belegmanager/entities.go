package belegmanager

import (
	"context"
	"database/sql"
)

const bmDocRFC3339Milli = "2006-01-02T15:04:05.000Z"

// queryer is implemented by *sqlx.DB and *sqlx.Tx.
type queryer interface {
	SelectContext(ctx context.Context, dest any, query string, args ...any) error
	GetContext(ctx context.Context, dest any, query string, args ...any) error
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Entity holds the columns common to the BmDoc_* tables.
type Entity struct {
	ID                uint32  `db:"id"`
	UUID              string  `db:"uuid"`
	Name              string  `db:"name"`
	DocType           *uint8  `db:"docType"`
	DeleteState       *uint8  `db:"deleteState"`
	DocDate           *string `db:"docDate"`
	TimestampCreated  *string `db:"timestampCreated"`
	Unread            *uint8  `db:"unread"`
	Sync              *uint8  `db:"sync"`
	NeedUpSync        *uint8  `db:"needUpSync"`
	NeedDownSync      *uint8  `db:"needDownSync"`
	TimestampLastSync *string `db:"timestampLastSync"`
}

func (e Entity) IsDeleted() bool {
	return e.DeleteState != nil && *e.DeleteState != 0
}

// Asset corresponds to the BmDoc_Asset table: a file in the data directory.
type Asset struct {
	Entity
	TargetDocType *uint8  `db:"targetDocType"`
	OcrState      *uint8  `db:"ocrState"`
	InternalPath  *string `db:"internalPath"`
	FileSyncState *uint8  `db:"fileSyncState"`
}

// Beleg corresponds to the BmDoc_Beleg table: a receipt.
type Beleg struct {
	Entity
	Number    *string  `db:"number"`
	Amount    *float64 `db:"amount"`
	Netto     *uint8   `db:"netto"`
	VAT       *float64 `db:"vat"`
	Comment   *string  `db:"comment"`
	BelegDate *string  `db:"belegDate"`
}

// Link corresponds to the BmDoc_LinkTable table, linking e.g. an asset or a category (source) to a Beleg (target).
type Link struct {
	ID         uint32 `db:"id"`
	SourceUUID string `db:"sourceUuid"`
	TargetUUID string `db:"targetUuid"`
}

// Category corresponds to the BmDoc_Kategorie table.
type Category struct {
	Entity
}

type BelegData struct {
	// Name is the title shown in BelegManager.
	Name   string
	Number string
	// Date is YYYY-MM-DD.
	Date *string
	// Amount is gross.
	Amount *float64
	// VAT is the rate in percent.
	VAT     *float64
	Comment string
	// Categories are linked by name; missing ones are created.
	Categories []string
}
