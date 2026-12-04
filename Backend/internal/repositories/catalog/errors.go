package catalog

import (
	"errors"
	"fmt"

	"github.com/lib/pq"

	"pay-langgan/internal/utils"
)

// errNothingChanged stops audit.Run before it records an entry for a no-op.
var errNothingChanged = errors.New("nothing changed")

// inUse turns a foreign-key violation on delete into ErrConflict: the row is
// still referenced by a subscription or an order and can only be archived.
func inUse(err error, what string) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23503" {
		return fmt.Errorf("%w: %s masih dipakai langganan atau pesanan", utils.ErrConflict, what)
	}
	return fmt.Errorf("delete %s: %w", what, err)
}
