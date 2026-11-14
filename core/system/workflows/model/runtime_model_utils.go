package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/persistence/collection"
	"github.com/asaidimu/go-anansi/v8/core/query"
)

// Typed helpers over the secure-workflow-runtime collections. The generated
// ModelCollection gives generic CRUD; these helpers add the domain semantics
// (lookup by definition/run/principal, lifecycle transitions) used by the
// identity, session, and budget packages.

// --- principals ---------------------------------------------------------------

// CreatePrincipal persists a workflow principal.
func (m *SystemWorkflowPrincipalss) CreatePrincipal(ctx context.Context, def *SystemWorkflowPrincipals) (*SystemWorkflowPrincipals, error) {
	now := time.Now().UnixMilli()
	def.CreatedAt = &now
	def.UpdatedAt = &now
	return m.Create(ctx, def)
}

// GetPrincipalByID returns a principal by ID, or nil if not found.
func (m *SystemWorkflowPrincipalss) GetPrincipalByID(ctx context.Context, id string) (*SystemWorkflowPrincipals, error) {
	p, err := m.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, collection.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if p == nil || p.ID == "" {
		return nil, nil
	}
	return p, nil
}

// GetPrincipalByDefinition returns the principal for a definition, or nil.
func (m *SystemWorkflowPrincipalss) GetPrincipalByDefinition(ctx context.Context, defID string) (*SystemWorkflowPrincipals, error) {
	q := query.NewQueryBuilder().Where("definition_id").Eq(defID).Build()
	rows, err := m.Read(ctx, &q)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// UpdatePrincipalStatus applies a validated lifecycle transition.
func (m *SystemWorkflowPrincipalss) UpdatePrincipalStatus(ctx context.Context, id string, status, reason string) (*SystemWorkflowPrincipals, error) {
	existing, err := m.GetPrincipalByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("principal %q not found", id)
	}
	now := time.Now().UnixMilli()
	existing.Status = status
	existing.UpdatedAt = &now
	if reason != "" {
		r := reason
		existing.SuspendedReason = &r
	} else {
		existing.SuspendedReason = nil
	}
	return m.Update(ctx, id, existing)
}

// --- manifests -----------------------------------------------------------------

// CreateManifest persists a manifest version.
func (m *SystemWorkflowManifestss) CreateManifest(ctx context.Context, def *SystemWorkflowManifests) (*SystemWorkflowManifests, error) {
	now := time.Now().UnixMilli()
	def.CreatedAt = &now
	return m.Create(ctx, def)
}

// GetManifestByID returns a manifest by ID, or nil.
func (m *SystemWorkflowManifestss) GetManifestByID(ctx context.Context, id string) (*SystemWorkflowManifests, error) {
	doc, err := m.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, collection.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if doc == nil || doc.ID == "" {
		return nil, nil
	}
	return doc, nil
}

// ListManifestsByDefinition returns all manifest versions of a definition
// (ascending by version).
func (m *SystemWorkflowManifestss) ListManifestsByDefinition(ctx context.Context, defID string) ([]*SystemWorkflowManifests, error) {
	q := query.NewQueryBuilder().Where("definition_id").Eq(defID).Build()
	rows, err := m.Read(ctx, &q)
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].Version < rows[i].Version {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
	return rows, nil
}

// --- grants (approval snapshots) -------------------------------------------------

// CreateGrant persists an approval snapshot.
func (m *SystemWorkflowGrantss) CreateGrant(ctx context.Context, def *SystemWorkflowGrants) (*SystemWorkflowGrants, error) {
	return m.Create(ctx, def)
}

// GetGrantForManifest returns the latest grant decision for a manifest hash.
func (m *SystemWorkflowGrantss) GetGrantForManifest(ctx context.Context, defID, manifestHash string) (*SystemWorkflowGrants, error) {
	q := query.NewQueryBuilder().
		Where("definition_id").Eq(defID).
		Where("manifest_hash").Eq(manifestHash).Build()
	rows, err := m.Read(ctx, &q)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	latest := rows[0]
	for _, r := range rows[1:] {
		if r.DecidedAt > latest.DecidedAt {
			latest = r
		}
	}
	return latest, nil
}

// --- run snapshots ----------------------------------------------------------------

// CreateRunSnapshot persists the frozen runtime principal for a run.
func (m *SystemWorkflowRunSnapshotss) CreateRunSnapshot(ctx context.Context, def *SystemWorkflowRunSnapshots) (*SystemWorkflowRunSnapshots, error) {
	now := time.Now().UnixMilli()
	def.CreatedAt = &now
	return m.Create(ctx, def)
}

// GetRunSnapshot returns the snapshot for a run, or nil.
func (m *SystemWorkflowRunSnapshotss) GetRunSnapshot(ctx context.Context, runID string) (*SystemWorkflowRunSnapshots, error) {
	q := query.NewQueryBuilder().Where("run_id").Eq(runID).Build()
	rows, err := m.Read(ctx, &q)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}
