package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/AlexGalhardo/vukem/database"

	"github.com/AlexGalhardo/toolsusy/app/models"
	"github.com/AlexGalhardo/toolsusy/internal/detect"
	"github.com/AlexGalhardo/toolsusy/internal/files"
	"github.com/AlexGalhardo/toolsusy/internal/jobs"
)

// InputError says why an upload cannot be the input of a conversion. Each
// caller words it for its own screen.
type InputError struct {
	// Unreadable is the type of a file the tool cannot read. Empty means there
	// is no such upload for this account.
	Unreadable string
}

func (e *InputError) Error() string {
	if e.Unreadable == "" {
		return "services: no such upload"
	}

	return "services: the tool cannot read " + e.Unreadable
}

// ErrInputAlreadyUsed rolls back a conversion whose input another one took.
var ErrInputAlreadyUsed = errors.New("services: the upload was already used")

// Inputs loads the account's uploads, in the order given, and refuses one the
// tool cannot read before a worker is spent on it. It returns their total size.
func Inputs(
	ctx context.Context,
	store *files.Store,
	userID string,
	tool jobs.Tool,
	ids []string,
) ([]models.File, int64, error) {
	accepted, _ := tool.(jobs.Accepter)

	out := make([]models.File, 0, len(ids))

	var total int64

	for _, id := range ids {
		// Someone else's upload and one that does not exist are the same
		// answer, so an id cannot be probed.
		input, err := store.Find(ctx, userID, id)
		if err != nil {
			return nil, 0, &InputError{}
		}

		if accepted != nil && !slices.Contains(accepted.Accepted(), input.MIME) {
			kind, _ := detect.KindOf(input.MIME)
			if kind.Label == "" {
				kind.Label = input.MIME
			}

			return nil, 0, &InputError{Unreadable: kind.Label}
		}

		out = append(out, input)
		total += input.SizeBytes
	}

	return out, total, nil
}

// AttachInputs is the jobs.Submission.Attach that binds the uploads to the
// conversion in its own transaction, in order, and extends their expiry to
// cover minLifetime so a queued conversion's input is never swept before its
// worker opens it.
func AttachInputs(
	store *files.Store,
	userID string,
	inputs []models.File,
	minLifetime time.Duration,
) func(context.Context, database.Executor, string) error {
	return func(ctx context.Context, ex database.Executor, conversionID string) error {
		for i := range inputs {
			attached, err := store.AttachTx(ctx, ex, userID, inputs[i].ID, conversionID)
			if err != nil {
				return err
			}

			if !attached {
				return ErrInputAlreadyUsed
			}

			if err := store.ExtendTx(ctx, ex, inputs[i].ID, minLifetime); err != nil {
				return err
			}
		}

		return nil
	}
}
