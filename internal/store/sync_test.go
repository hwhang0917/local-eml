package store

import (
	"context"
	"path/filepath"
	"testing"
)

// TestFullSyncOnEveryConnection checks the synchronous level on several pool
// connections: it is a per-connection setting, so it has to come from the DSN.
func TestFullSyncOnEveryConnection(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts []Option
		want int
	}{
		{"default NORMAL", nil, 1},
		{"FullSync", []Option{FullSync()}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"), tc.opts...)
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			t.Cleanup(func() { _ = s.Close() })
			for i := 0; i < 3; i++ {
				conn, err := s.DB.Conn(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				var got int
				if err := conn.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&got); err != nil {
					t.Fatal(err)
				}
				if got != tc.want {
					t.Fatalf("connection %d: synchronous = %d, want %d", i, got, tc.want)
				}
			}
		})
	}
}
