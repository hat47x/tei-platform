package main

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func TestZZMeasureRevocation(t *testing.T) {
	db := normalStartDB(t)
	root := shelfWorkspace(t, shelfShape{statusInput: true})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	shelfPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	label := func(i int) string { return fmt.Sprintf("SL-W%d", i) }
	const other = "SL-X"
	for i := 0; i < 8; i++ {
		appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+label(i))
	}
	appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+other)
	role := func(resource string) string {
		if strings.HasSuffix(resource, other) {
			return "B"
		}
		return "A"
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	mode := ""
	address := freeLoopbackAddress(t)
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	const question = `select enabled from public.role_permission where role = $1`
	ask := func(row *sql.Row) error {
		var enabled bool
		if err := row.Scan(&enabled); err != nil {
			return err
		}
		if !enabled {
			return errHostEffectDenied
		}
		return nil
	}
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect: func(ctx context.Context, _, resource string) error {
				return ask(db.QueryRowContext(ctx, question, role(resource)))
			},
			confirmEffect: func(ctx context.Context, tx *sql.Tx, _, resource string) error {
				lock := " for share"
				if mode == "update" {
					lock = " for update"
				}
				if strings.HasPrefix(mode, "key") {
					if _, err := tx.ExecContext(ctx, `select pg_advisory_xact_lock_shared(hashtextextended($1, 0))`, "role_permission/"+role(resource)); err != nil {
						return err
					}
				}
				if err := ask(tx.QueryRowContext(ctx, question+lock, role(resource))); err != nil {
					return err
				}
				_, err := tx.ExecContext(ctx, `select pg_sleep(0.2)`)
				return err
			},
		}, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
			"-serve-read-from-db", "-declared-update-config", shelfPath,
		})
	}()
	defer func() { cancel(); <-done; _, _ = db.Exec(`drop table if exists public.role_permission`) }()
	var stderr bytes.Buffer
	waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &stderr)
	normalStartLineTables(t, db)
	shelfTables(t, db)
	exec(`drop table if exists public.role_permission`)
	exec(`create table public.role_permission (role text primary key, enabled boolean not null)`)
	for i := 0; i < 8; i++ {
		exec(`insert into public.shelf_labels select $1, status, row_version, caption from public.shelf_labels where label_code = 'SL-1'`, label(i))
	}
	exec(`insert into public.shelf_labels select $1, status, row_version, caption from public.shelf_labels where label_code = 'SL-1'`, other)
	save := func(code string) shelfAnswer {
		exec(`update public.shelf_labels set status = 'draft', row_version = 1 where label_code = $1`, code)
		return shelfPost(t, "http://"+address+"/shelf-labels/approve", sessionKey, csrfIssuer, "editor",
			map[string]any{"label_code": code, "expectedVersion": "1", "workspaceRevision": revision})
	}
	for _, n := range []int{4, 8} {
		for _, m := range []string{"update", "share", "share+table", "key", "key, writer without it"} {
			for rep := 1; rep <= 3; rep++ {
				mode = m
				exec(`truncate public.role_permission`)
				exec(`insert into public.role_permission values ('A', true), ('B', true)`)
				type obs struct {
					start, end time.Time
					status     int
					code       string
				}
				var mu sync.Mutex
				var as, bs []obs
				stop := make(chan struct{})
				var wg sync.WaitGroup
				run := func(code string, into *[]obs) {
					defer wg.Done()
					for {
						select {
						case <-stop:
							return
						default:
						}
						s := time.Now()
						a := save(code)
						mu.Lock()
						*into = append(*into, obs{s, time.Now(), a.status, a.answer.Code})
						mu.Unlock()
					}
				}
				for i := 0; i < n; i++ {
					wg.Add(1)
					go run(label(i), &as)
					time.Sleep(200 * time.Millisecond / time.Duration(n))
				}
				wg.Add(1)
				go run(other, &bs)
				time.Sleep(900 * time.Millisecond)
				conn, err := db.Conn(ctx)
				if err != nil {
					t.Fatal(err)
				}
				sent := time.Now()
				revoke := func() error {
					tx, err := conn.BeginTx(ctx, nil)
					if err != nil {
						return err
					}
					defer tx.Rollback()
					steps := []string{`set local lock_timeout = '6s'`}
					switch m {
					case "share+table":
						steps = append(steps, `lock table public.role_permission in exclusive mode`)
					case "key":
						steps = append(steps, `select pg_advisory_xact_lock(hashtextextended('role_permission/A', 0))`)
					}
					for _, q := range append(steps, `update public.role_permission set enabled = false where role = 'A'`) {
						if _, err := tx.ExecContext(ctx, q); err != nil {
							return err
						}
					}
					return tx.Commit()
				}
				rerr := revoke()
				finished := time.Now()
				conn.Close()
				var enabled bool
				if err := db.QueryRow(question, "A").Scan(&enabled); err != nil {
					t.Fatal(err)
				}
				time.Sleep(500 * time.Millisecond)
				close(stop)
				wg.Wait()
				after := map[string]int{}
				before := 0
				for _, o := range as {
					if o.start.After(finished) {
						after[fmt.Sprintf("%d %s", o.status, o.code)]++
					} else if o.status == http.StatusOK {
						before++
					}
				}
				var idle, during time.Duration
				bad := 0
				for _, o := range bs {
					d := o.end.Sub(o.start)
					if o.status != http.StatusOK {
						bad++
					}
					if o.end.Before(sent) {
						idle = max(idle, d)
					} else if o.start.Before(finished) {
						during = max(during, d)
					}
				}
				result := "revoked"
				if rerr != nil {
					result = "NOT revoked: " + rerr.Error()
				}
				fmt.Printf("RESULT n=%d mode=%q rep=%d wait=%.2fs %s | permission left=%v | saves before=%d after=%v | other row max: before %.2fs, during %.2fs, refused %d\n",
					n, m, rep, finished.Sub(sent).Seconds(), result, enabled, before, after, idle.Seconds(), during.Seconds(), bad)
			}
		}
	}
}
