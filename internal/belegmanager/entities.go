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
	ID                uint32  `db:"id"`                // INTEGER, primary key
	UUID              string  `db:"uuid"`              // TEXT
	Name              string  `db:"name"`              // TEXT
	DocType           *uint8  `db:"docType"`           // INTEGER, nullable
	DeleteState       *uint8  `db:"deleteState"`       // INTEGER
	DocDate           *string `db:"docDate"`           // TEXT, nullable
	TimestampCreated  *string `db:"timestampCreated"`  // TEXT, nullable
	Unread            *uint8  `db:"unread"`            // INTEGER, nullable
	Sync              *uint8  `db:"sync"`              // INTEGER, nullable
	NeedUpSync        *uint8  `db:"needUpSync"`        // INTEGER, nullable
	NeedDownSync      *uint8  `db:"needDownSync"`      // INTEGER, nullable
	TimestampLastSync *string `db:"timestampLastSync"` // TEXT, nullable
}

// IsDeleted reports whether the entity was deleted in BelegManager.
func (e Entity) IsDeleted() bool {
	return e.DeleteState != nil && *e.DeleteState != 0
}

// Asset corresponds to the BmDoc_Asset table: a file in the data directory.
type Asset struct {
	Entity
	TargetDocType *uint8  `db:"targetDocType"` // INTEGER, nullable
	OcrState      *uint8  `db:"ocrState"`      // INTEGER, nullable
	InternalPath  *string `db:"internalPath"`  // TEXT
	FileSyncState *uint8  `db:"fileSyncState"` // INTEGER, default (non-null)
}

// Beleg corresponds to the BmDoc_Beleg table: a receipt.
type Beleg struct {
	Entity
	Number    *string  `db:"number"`    // TEXT, nullable
	Amount    *float64 `db:"amount"`    // DOUBLE, nullable
	Netto     *uint8   `db:"netto"`     // INTEGER, nullable
	VAT       *float64 `db:"vat"`       // DOUBLE, nullable
	Comment   *string  `db:"comment"`   // TEXT, nullable
	BelegDate *string  `db:"belegDate"` // TEXT, nullable
}

// Link corresponds to the BmDoc_LinkTable table, linking e.g. an asset or a category (source) to a Beleg (target).
type Link struct {
	ID         uint32 `db:"id"`         // INTEGER, primary key
	SourceUUID string `db:"sourceUuid"` // TEXT
	TargetUUID string `db:"targetUuid"` // TEXT
}

// Category corresponds to the BmDoc_Kategorie table.
type Category struct {
	Entity
}

// BelegData holds the values of a Beleg to create or update.
type BelegData struct {
	// Name is the title shown in BelegManager.
	Name string
	// Number is the invoice number.
	Number string
	// Date is the invoice date as YYYY-MM-DD, or nil if unknown.
	Date *string
	// Amount is the gross amount, or nil if unknown.
	Amount *float64
	// VAT is the VAT rate in percent, or nil if unknown.
	VAT *float64
	// Comment is a free text.
	Comment string
}
