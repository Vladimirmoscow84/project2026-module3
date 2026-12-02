package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
)

type seedCapture struct {
	hashes []string
}

type seedDriver struct {
	capture *seedCapture
}

func (d seedDriver) Open(string) (driver.Conn, error) {
	return seedConn{capture: d.capture}, nil
}

type seedConn struct {
	capture *seedCapture
}

func (c seedConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported")
}
func (c seedConn) Close() error { return nil }
func (c seedConn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported")
}
func (c seedConn) ExecContext(_ context.Context, _ string, args []driver.NamedValue) (driver.Result, error) {
	if len(args) != 2 {
		return nil, errors.New("unexpected seed arguments")
	}
	hash, ok := args[1].Value.(string)
	if !ok || hash == "" {
		return nil, errors.New("seed hash missing")
	}
	c.capture.hashes = append(c.capture.hashes, hash)
	return seedResult{}, nil
}

type seedResult struct{}

func (seedResult) LastInsertId() (int64, error) { return 0, nil }
func (seedResult) RowsAffected() (int64, error) { return 1, nil }

func TestSeedUsesOneSharedTrainingPassword(t *testing.T) {
	capture := &seedCapture{}
	driverName := "seed-capture"
	sql.Register(driverName, seedDriver{capture: capture})
	db, err := sql.Open(driverName, "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	const password = "synthetic-seed-value"
	t.Setenv("SEED_PASSWORD", password)
	if err := seed(db); err != nil {
		t.Fatal(err)
	}
	if len(capture.hashes) != 2 {
		t.Fatalf("seed writes=%d, want 2", len(capture.hashes))
	}
	if capture.hashes[0] != capture.hashes[1] {
		t.Fatal("seed generated different hashes for the two training users")
	}
	if !CheckPassword(capture.hashes[0], password) {
		t.Fatal("seed hash does not match the synthetic training value")
	}
}
