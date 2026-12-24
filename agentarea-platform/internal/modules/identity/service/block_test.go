package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

type blockStore struct {
	Store
	done []string
	err  error
}

func (s *blockStore) RecordBlock(_ context.Context, _ db.Querier, userID, reason string, _ time.Time) error {
	s.done = append(s.done, "record "+userID+" "+reason)
	return s.err
}

func (s *blockStore) DeactivateEveryAPIKeyOf(context.Context, db.Querier, string, time.Time) (int64, error) {
	s.done = append(s.done, "keys off")
	return 2, nil
}

func (s *blockStore) DropBlock(context.Context, db.Querier, string) (bool, error) {
	s.done = append(s.done, "drop")
	return true, nil
}

type blockDirectory struct {
	Directory
	done []string
	err  error
}

func (d *blockDirectory) Block(context.Context, string) error {
	d.done = append(d.done, "block")
	return d.err
}

func (d *blockDirectory) Unblock(context.Context, string) error {
	d.done = append(d.done, "unblock")
	return d.err
}

func TestBlockUserTriesEachStepAndHidesNoFailure(t *testing.T) {
	ctx := context.Background()
	down := errors.New("down")
	for _, c := range []struct {
		name              string
		dbErr, providerEr error
		keys              int64
	}{{name: "both work", keys: 2}, {name: "provider down", providerEr: down, keys: 2}, {name: "database down", dbErr: down}} {
		st, dir := &blockStore{err: c.dbErr}, &blockDirectory{err: c.providerEr}
		s := New(Deps{Store: st, Directory: dir, DB: fakeDB{}, Now: time.Now}, nil)
		keys, err := s.BlockUser(ctx, "u1", "why")
		if keys != c.keys || (err != nil) != (c.dbErr != nil || c.providerEr != nil) {
			t.Errorf("%s: %d keys, %v", c.name, keys, err)
		}
		if st.done[0] != "record u1 why" || !slices.Equal(dir.done, []string{"block"}) {
			t.Errorf("%s: store %v, provider %v", c.name, st.done, dir.done)
		}
	}
	// Someone the provider still keeps out must not look let in.
	st, dir := &blockStore{}, &blockDirectory{err: down}
	s := New(Deps{Store: st, Directory: dir, DB: fakeDB{}, Now: time.Now}, nil)
	if was, err := s.UnblockUser(ctx, "u1"); was || err == nil || len(st.done) > 0 {
		t.Errorf("unblock with the provider down: %t %v %v", was, err, st.done)
	}
}
