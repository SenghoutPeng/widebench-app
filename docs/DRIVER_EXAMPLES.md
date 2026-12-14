# Go Driver Configuration Examples

WideBench uses three production Go drivers simultaneously inside one Go binary. Because `github.com/scylladb/gocql` declares `module github.com/gocql/gocql` in its `go.mod`, WideBench uses a `replace` directive in `backend/go.mod` so `github.com/apache/cassandra-gocql-driver/v2` and `github.com/scylladb/gocql` coexist cleanly without symbol conflicts.

---

## 1. Apache HBase (`github.com/tsuna/gohbase`)

```go
package main

import (
	"context"
	"time"

	"github.com/tsuna/gohbase"
	"github.com/tsuna/gohbase/hrpc"
)

func hbaseExample() error {
	client := gohbase.NewClient(
		"10.0.0.10:2181,10.0.0.11:2181",
		gohbase.RegionLookupTimeout(10*time.Second),
		gohbase.RegionReadTimeout(10*time.Second),
		gohbase.ZookeeperTimeout(10*time.Second),
	)
	defer client.Close()

	values := map[string]map[string][]byte{
		"cf": {
			"device_id": []byte("sensor-000001"),
			"status":    []byte("online"),
		},
	}
	put, err := hrpc.NewPutStr(
		context.Background(),
		"sensor_readings",
		"sensor-000001|1796083200000000000",
		values,
		hrpc.Durability(hrpc.SyncWal),
	)
	if err != nil {
		return err
	}
	_, err = client.Put(put)
	return err
}
```

---

## 2. Apache Cassandra (`github.com/apache/cassandra-gocql-driver/v2`)

```go
package main

import (
	"context"
	"time"

	cassgocql "github.com/apache/cassandra-gocql-driver/v2"
)

func cassandraExample() error {
	cluster := cassgocql.NewCluster("10.0.0.11", "10.0.0.12", "10.0.0.13")
	cluster.Port = 9042
	cluster.Keyspace = "sensor_data"
	cluster.Consistency = cassgocql.Quorum
	cluster.ConnectTimeout = 10 * time.Second
	cluster.Timeout = 10 * time.Second
	cluster.NumConns = 4
	cluster.PoolConfig.HostSelectionPolicy = cassgocql.TokenAwareHostPolicy(cassgocql.RoundRobinHostPolicy())

	session, err := cluster.CreateSession()
	if err != nil {
		return err
	}
	defer session.Close()

	return session.Query(
		`INSERT INTO sensor_readings (device_id, ts, temperature) VALUES (?, ?, ?)`,
		"sensor-000001", time.Now().UTC(), 24.8,
	).WithContext(context.Background()).Exec()
}
```

---

## 3. ScyllaDB (`github.com/scylladb/gocql` via `replace`)

`backend/go.mod`:
```
require github.com/gocql/gocql v1.7.0
replace github.com/gocql/gocql => github.com/scylladb/gocql v1.20.0
```

```go
package main

import (
	"context"
	"time"

	scyllagocql "github.com/gocql/gocql"
)

func scyllaExample() error {
	cluster := scyllagocql.NewCluster("10.0.0.12", "10.0.0.13", "10.0.0.14")
	cluster.Port = 9042
	cluster.Keyspace = "sensor_data"
	cluster.Consistency = scyllagocql.LocalQuorum
	cluster.ConnectTimeout = 10 * time.Second
	cluster.Timeout = 10 * time.Second
	cluster.NumConns = 4
	cluster.PoolConfig.HostSelectionPolicy = scyllagocql.TokenAwareHostPolicy(scyllagocql.RoundRobinHostPolicy())

	session, err := cluster.CreateSession()
	if err != nil {
		return err
	}
	defer session.Close()

	return session.Query(
		`INSERT INTO sensor_readings (device_id, ts, temperature) VALUES (?, ?, ?)`,
		"sensor-000001", time.Now().UTC(), 24.8,
	).WithContext(context.Background()).Exec()
}
```

