package store

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
)

// Every pooled connection must get the setting, not just the first one, so
// it has to travel in the DSN like the other per-connection pragmas.
func TestMmapOnEveryConnection(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts []Option
		want int64
	}{
		{"default", nil, mmapSize},
		{"browser app", []Option{NoMmap()}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, err := Open(ctx, filepath.Join(t.TempDir(), "x.db"), tc.opts...)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			// Hold several connections at once so the pool opens new ones.
			var wg sync.WaitGroup
			errs := make(chan error, 6)
			got := make(chan int64, 6)
			start := make(chan struct{})
			for i := 0; i < 6; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					conn, err := s.DB.Conn(ctx)
					if err != nil {
						errs <- err
						return
					}
					defer conn.Close()
					<-start
					var n int64
					if err := conn.QueryRowContext(ctx, `PRAGMA mmap_size`).Scan(&n); err != nil {
						errs <- err
						return
					}
					got <- n
				}()
			}
			close(start)
			wg.Wait()
			close(errs)
			close(got)
			for err := range errs {
				t.Fatal(err)
			}
			for n := range got {
				if n != tc.want {
					t.Errorf("mmap_size = %d, want %d", n, tc.want)
				}
			}
		})
	}
}
