package adapter

import "fmt"

// NewAdapter instantiates the concrete DatabaseAdapter corresponding to cfg.DBType.
func NewAdapter(cfg ConnectionConfig) (DatabaseAdapter, error) {
	switch cfg.DBType {
	case DBHBase:
		return NewHBaseAdapter(cfg)
	case DBCassandra:
		return NewCassandraAdapter(cfg)
	case DBScyllaDB:
		return NewScyllaDBAdapter(cfg)
	default:
		return nil, fmt.Errorf("unsupported database type %q", cfg.DBType)
	}
}

