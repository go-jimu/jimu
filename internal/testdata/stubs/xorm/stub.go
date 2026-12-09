// Package xorm is a stub for jimu lint fixtures.
package xorm

// Stub keeps the package non-empty.
const Stub = 1

// Engine is a stub database engine.
type Engine struct{}

// Session is a stub session.
type Session struct{}

// SyncOptions is a stub.
type SyncOptions struct{}

// NewSession returns a session.
func (e *Engine) NewSession() *Session { return &Session{} }

// Sync is a stub schema sync.
func (e *Engine) Sync(beans ...any) error { return nil }

// Sync2 is a stub schema sync.
func (e *Engine) Sync2(beans ...any) error { return nil }

// SyncWithOptions is a stub schema sync.
func (e *Engine) SyncWithOptions(opts SyncOptions, beans ...any) error { return nil }

// CreateTables is a stub table creation.
func (e *Engine) CreateTables(beans ...any) error { return nil }

// Sync is a stub schema sync.
func (s *Session) Sync(beans ...any) error { return nil }

// Sync2 is a stub schema sync.
func (s *Session) Sync2(beans ...any) error { return nil }

// SyncWithOptions is a stub schema sync.
func (s *Session) SyncWithOptions(opts SyncOptions, beans ...any) error { return nil }

// CreateTable is a stub table creation.
func (s *Session) CreateTable(bean any) error { return nil }

// Get is a stub query.
func (s *Session) Get(bean any) (bool, error) { return false, nil }

// Insert is a stub insert.
func (s *Session) Insert(beans ...any) (int64, error) { return 0, nil }

// ID scopes the session to a primary key.
func (s *Session) ID(id any) *Session { return s }

// SQL runs a raw query.
func (s *Session) SQL(query any, args ...any) *Session { return s }

// Update updates rows.
func (s *Session) Update(bean any, condiBean ...any) (int64, error) { return 0, nil }

// Find reads rows.
func (s *Session) Find(rowsSlicePtr any, condiBean ...any) error { return nil }
