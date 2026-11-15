package main

import (
	"context"
	"encoding/json"

	"github.com/strelov1/freehire/internal/ai/descstructure"
	"github.com/strelov1/freehire/internal/platform/db"
)

// dbStore adapts the generated queries to descstructure.Store. The claim, the guarded write
// and the refund are each one statement, so none needs a transaction here.
type dbStore struct {
	q           *db.Queries
	version     int32
	maxAttempts int32
	maxChars    int32
}

func newDBStore(q *db.Queries, version int, maxAttempts int32, maxChars int32) *dbStore {
	return &dbStore{q: q, version: int32(version), maxAttempts: maxAttempts, maxChars: maxChars}
}

func (s *dbStore) Claim(ctx context.Context, batch, leaseSeconds int) ([]descstructure.Claimed, error) {
	rows, err := s.q.ClaimDescriptionStructureBatch(ctx, db.ClaimDescriptionStructureBatchParams{
		MaxChars:      s.maxChars,
		TargetVersion: s.version,
		MaxAttempts:   s.maxAttempts,
		LeaseSeconds:  int32(leaseSeconds),
		BatchSize:     int32(batch),
	})
	if err != nil {
		return nil, err
	}
	out := make([]descstructure.Claimed, len(rows))
	for i, r := range rows {
		out[i] = descstructure.Claimed{JobID: r.ID, Title: r.Title, Company: r.Company, Description: r.Description}
	}
	return out, nil
}

func (s *dbStore) Complete(ctx context.Context, c descstructure.Claimed, payload json.RawMessage) (bool, error) {
	n, err := s.q.CompleteDescriptionStructure(ctx, db.CompleteDescriptionStructureParams{
		Structured:        payload,
		TargetVersion:     s.version,
		ID:                c.JobID,
		SourceDescription: c.Description,
	})
	return n > 0, err
}

func (s *dbStore) Refund(ctx context.Context, jobID int64) error {
	return s.q.RefundDescriptionStructureAttempt(ctx, jobID)
}

func (s *dbStore) backlog(ctx context.Context) (int64, error) {
	return s.q.DescriptionStructureBacklog(ctx, db.DescriptionStructureBacklogParams{
		MaxChars:      s.maxChars,
		TargetVersion: s.version,
		MaxAttempts:   s.maxAttempts,
	})
}
