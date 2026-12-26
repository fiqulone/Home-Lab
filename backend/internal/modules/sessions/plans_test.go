package sessions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"homelabs/internal/modules/backup"
	"homelabs/internal/modules/storage"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func (f *fixture) archiveSQL(t *testing.T, q string, args ...any) {
	t.Helper()
	if err := f.store.Transaction(t.Context(), func(tx *sql.Tx) error { _, e := tx.Exec(q, args...); return e }); err != nil {
		t.Fatal(err)
	}
}
func (f *fixture) stepUp(t *testing.T, token string) string {
	t.Helper()
	f.at = f.at.Add(time.Minute)
	f.ip = f.ip.Next()
	token, err := f.Reauth(t.Context(), token, f.pass, otpCode(t, f.seed, f.at), f.ip)
	if err != nil {
		t.Fatal(err)
	}
	return token
}
func TestArchiveWorkflow(t *testing.T) {
	ctx := t.Context()
	f := newFixture(t)
	token := f.login(t)
	f.archiveSQL(t, "INSERT INTO backup_repositories VALUES ('safe',?,1,1,1,1,1,30,'notes')", strings.Repeat("a", 64))
	grant := func(cap string) {
		f.archiveSQL(t, `INSERT INTO archive_permissions VALUES(?,'safe',?,?)`, f.id, cap, f.at.Add(48*time.Hour).Unix())
	}
	grant("backup")
	p := backup.Plan{Repository: "safe", Source: "notes", Period: "daily", Zone: "Asia/Jakarta", Days: 30, RPO: 24, RTO: 2, Hour: 2}
	if err := f.SavePlan(ctx, token, "", p); !errors.Is(err, ErrForbidden) {
		t.Fatal("reauth", err)
	}
	token = f.stepUp(t, token)
	p.Days = 1
	if err := f.SavePlan(ctx, token, "", p); err == nil {
		t.Fatal("reduced retention")
	}
	p.Days = 30
	if err := f.SavePlan(ctx, token, "", p); err != nil {
		t.Fatal(err)
	}
	worker := func(ctx context.Context, task backup.Task) (backup.Evidence, error) {
		if task.Operation != "backup" {
			return task.Evidence, nil
		}
		return backup.Evidence{LocalCopy: true, Digest: strings.Repeat("b", 64), Version: "v", Size: 1234, Until: f.at.AddDate(0, 0, 31).Unix()}, nil
	}
	i := 0
	run := func(in ArchiveInput, ok bool) ArchiveJob {
		t.Helper()
		i++
		job, e := f.RunArchive(ctx, token, fmt.Sprintf("11111111-2222-4333-8444-%012d", i), in, worker)
		if (e == nil) != ok || ok && job.State != "success" {
			t.Fatal("job", job, e)
		}
		return job
	}
	snap := run(ArchiveInput{Repository: "safe"}, true)
	in := ArchiveInput{Snapshot: snap.ID, Phase: "review"}
	run(in, false)
	grant("restore")
	review := run(in, true)
	in.Phase, in.Ticket, in.Confirm = "stage", review.Ticket, snap.ID
	run(in, false)
	token = f.stepUp(t, token)
	in.Local = true
	run(in, false)
	in.Local = false
	run(in, true)
	run(in, false)
	if _, e := f.ArchiveList(ctx, token, snap.ID, false); e != nil {
		t.Fatal(e)
	}
	plans, e := f.ArchiveList(ctx, token, "", true)
	if e != nil {
		t.Fatal(e)
	}
	due := plans.([]Schedule)[0].Due
	if plans.([]Schedule)[0].DrillDue || plans.([]Schedule)[0].LastStage != f.at.Unix() {
		t.Fatal("stage history")
	}
	f.at = time.Unix(due, 0)
	job, e := f.runArchive(ctx, "", "", ArchiveInput{}, true, worker)
	if e != nil || job.State != "success" {
		t.Fatal("schedule", e)
	}
	if _, e = f.runArchive(ctx, "", "", ArchiveInput{}, true, worker); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("duplicate", e)
	}
	f.archiveSQL(t, `UPDATE archive_runs SET state='running' WHERE id=?`, job.ID)
	if interrupted, e := f.RecoverArchives(ctx); e != nil || !interrupted {
		t.Fatal("interruption", e)
	}
	f.at = f.at.Add(72 * time.Hour)
	failed, e := f.runArchive(ctx, "", "", ArchiveInput{}, true, func(context.Context, backup.Task) (backup.Evidence, error) {
		t.Fatal("expired grant reached worker")
		return backup.Evidence{}, nil
	})
	if e != nil || failed.State != "failed" {
		t.Fatal("expired schedule", e)
	}
}

func TestScopedGuard(t *testing.T) {
	f := newFixture(t)
	token := f.login(t)
	ctx := t.Context()
	for _, volume := range []string{"aaaa", "bbbb"} {
		f.archiveSQL(t, "INSERT INTO approved_volumes VALUES (?,?,'panel','ext4',900,1)", volume, "/mnt/homelabs/"+volume)
		for _, action := range []string{"read", "upload", "manage"} {
			f.archiveSQL(t, "INSERT INTO resource_grants VALUES (?,'volume',?,'',?,?)", f.id, volume, action, f.at.Add(time.Hour).Unix())
		}
	}
	write := func(volume string, i int) error {
		req := storage.Transfer{Volume: storage.Approved{UUID: volume, Path: "/mnt/homelabs/" + volume, Manager: "panel", Filesystem: "ext4", Capacity: 900}, Change: storage.Change{Action: "upload", Path: "notes.txt"}}
		job, e := f.BeginFile(ctx, token, fmt.Sprintf("11111111-2222-4333-8444-%012d", i), req)
		if e != nil {
			return e
		}
		return f.EndFile(job, true)
	}
	for i := range 60 {
		if e := write("aaaa", i); e != nil {
			t.Fatal(i, e)
		}
	}
	if e := write("aaaa", 60); !errors.Is(e, ErrForbidden) {
		t.Fatal("burst", e)
	}
	if _, e := f.Current(ctx, token); e == nil {
		t.Fatal("session active")
	}
	f.at = f.at.Add(time.Minute)
	f.ip = netip.MustParseAddr("127.0.0.5")
	token = f.login(t)
	if e := write("bbbb", 61); e != nil {
		t.Fatal("other volume", e)
	}
	if e := write("aaaa", 62); !errors.Is(e, ErrForbidden) {
		t.Fatal("not suspended", e)
	}
	input := &GuardInput{Volume: "aaaa", Confirm: "aaaa", Action: "false-positive"}
	if _, e := f.Guard(ctx, token, input); !errors.Is(e, ErrForbidden) {
		t.Fatal("step up", e)
	}
	token = f.stepUp(t, token)
	if _, e := f.Guard(ctx, token, input); e != nil {
		t.Fatal(e)
	}
	if e := write("aaaa", 63); e != nil {
		t.Fatal("release", e)
	}
	input.Action = "suspend"
	if out, e := f.Guard(ctx, token, input); e != nil || len(out) != 1 {
		t.Fatal("suspend", e)
	}
	if e := write("aaaa", 64); !errors.Is(e, ErrForbidden) {
		t.Fatal("manual suspension", e)
	}
	input.Action = "release"
	if out, e := f.Guard(ctx, token, input); e != nil || len(out) != 0 {
		t.Fatal("manual release", e)
	}
}
