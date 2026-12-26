package memorypipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// PipelineRelocationEvidence proves the existing DB is readable for this owner,
// and pins its DB/WAL bytes and pending proposals across confirmation. It never
// initializes, copies, migrates, or rewrites the database.
type PipelineRelocationEvidence struct {
	Path      string   `json:"path"`
	ProjectID string   `json:"projectId"`
	Digest    string   `json:"digest"`
	Pending   []string `json:"pendingProposals"`
}

func InspectPipelineRelocation(ctx context.Context, root, id string) (PipelineRelocationEvidence, error) {
	s, err := OpenProjectStoreReadOnly(root)
	if err != nil {
		return PipelineRelocationEvidence{}, err
	}
	defer s.Close()
	var count int
	if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM projects WHERE project_id = ?", id).Scan(&count); err != nil {
		return PipelineRelocationEvidence{}, err
	}
	if count != 1 {
		return PipelineRelocationEvidence{}, fmt.Errorf("%w: database does not contain the selected project", ErrInvalidRequest)
	}
	proposals, err := s.ListProposals(ctx, id)
	if err != nil {
		return PipelineRelocationEvidence{}, err
	}
	result := PipelineRelocationEvidence{Path: s.Path(), ProjectID: id, Pending: []string{}}
	for _, p := range proposals {
		if p.Status == ProposalPending {
			result.Pending = append(result.Pending, p.ID)
		}
	}
	hash := sha256.New()
	encoded, _ := json.Marshal(proposals)
	_, _ = hash.Write(encoded)
	for _, suffix := range []string{"", "-wal"} {
		path := s.Path() + suffix
		before, e := os.Lstat(path)
		if os.IsNotExist(e) && suffix != "" {
			_, _ = hash.Write([]byte("no-wal"))
			continue
		}
		if e != nil || !before.Mode().IsRegular() || before.Size() > 1<<30 {
			return PipelineRelocationEvidence{}, ErrInvalidRequest
		}
		f, e := os.Open(path)
		if e != nil {
			return PipelineRelocationEvidence{}, ErrInvalidRequest
		}
		opened, e := f.Stat()
		if e != nil || !os.SameFile(before, opened) {
			f.Close()
			return PipelineRelocationEvidence{}, ErrConflict
		}
		_, _ = hash.Write([]byte(suffix))
		n, e := io.Copy(hash, io.LimitReader(f, 1<<30+1))
		f.Close()
		after, e2 := os.Lstat(path)
		if e != nil || e2 != nil || n != before.Size() || !os.SameFile(before, after) || before.ModTime() != after.ModTime() {
			return PipelineRelocationEvidence{}, ErrConflict
		}
	}
	result.Digest = "sha256:" + hex.EncodeToString(hash.Sum(nil))
	return result, nil
}
