package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"blob/src/auth"
	"blob/src/config"
	"blob/src/database"
	"blob/src/models"
	"blob/src/services"
	"blob/src/storage"

	"github.com/google/uuid"
)

func initCLIServices() {
	if config.Env == nil {
		config.Load()
	}
	if services.Blobs == nil {
		services.InitBlobService()
	}
	if services.Tenants == nil {
		services.InitTenantService()
	}
}

func adminCreateUser(args []string) int {
	initCLIServices()
	fs := flag.NewFlagSet("create-user", flag.ContinueOnError)
	name := fs.String("name", "", "tenant name")
	email := fs.String("email", "", "tenant email")
	quota := fs.Int64("quota-bytes", 10*1024*1024*1024, "storage quota in bytes (default 10 GiB)")
	keys := fs.Bool("keys", true, "issue initial bearer + s3 keys")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	t, issued, err := services.Tenants.Create(context.Background(), *name, *email, *quota, *keys)
	if err != nil {
		fmt.Fprintln(os.Stderr, "create-user:", err)
		return 1
	}
	fmt.Printf("id:          %s\nname:        %s\nemail:       %s\nquota_bytes: %d\nstatus:      %s\n", t.ID, t.Name, t.Email, t.QuotaBytes, t.Status)
	for _, k := range issued {
		if k.Type == "bearer" {
			fmt.Printf("bearer_key (%s): %s\n", k.ID, k.Token)
		} else {
			fmt.Printf("s3_key     (%s): access_key=%s secret_key=%s\n", k.ID, k.AccessKeyID, k.SecretKey)
		}
	}
	return 0
}

func adminListUsers(args []string) int {
	initCLIServices()
	fs := flag.NewFlagSet("list-users", flag.ContinueOnError)
	status := fs.String("status", "", "filter by status (active|blocked)")
	query := fs.String("q", "", "search by name or email")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	users, total, err := services.Tenants.List(context.Background(), *status, *query, 1, 100)
	if err != nil {
		fmt.Fprintln(os.Stderr, "list-users:", err)
		return 1
	}
	fmt.Printf("total: %d\n", total)
	for _, u := range users {
		fmt.Printf("%s\t%s\t%s\t%s\tused=%d\tquota=%d\n", u.ID, u.Status, u.Email, u.Name, u.UsedBytes, u.QuotaBytes)
	}
	return 0
}

func adminSetQuota(args []string) int {
	initCLIServices()
	fs := flag.NewFlagSet("set-quota", flag.ContinueOnError)
	idStr := fs.String("id", "", "tenant UUID")
	quota := fs.Int64("quota-bytes", 0, "new storage quota in bytes")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	id, err := uuid.Parse(strings.TrimSpace(*idStr))
	if err != nil {
		fmt.Fprintln(os.Stderr, "set-quota: valid --id is required")
		return 2
	}
	t, err := services.Tenants.UpdateQuota(context.Background(), id, *quota)
	if err != nil {
		fmt.Fprintln(os.Stderr, "set-quota:", err)
		return 1
	}
	fmt.Printf("updated %s quota_bytes=%d\n", t.ID, t.QuotaBytes)
	return 0
}

func adminSetStatus(args []string, status string) int {
	initCLIServices()
	fs := flag.NewFlagSet(status, flag.ContinueOnError)
	idStr := fs.String("id", "", "tenant UUID")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	id, err := uuid.Parse(strings.TrimSpace(*idStr))
	if err != nil {
		fmt.Fprintln(os.Stderr, status+": valid --id is required")
		return 2
	}
	t, err := services.Tenants.Update(context.Background(), id, nil, nil, &status)
	if err != nil {
		fmt.Fprintln(os.Stderr, status+":", err)
		return 1
	}
	fmt.Printf("tenant %s status=%s\n", t.ID, t.Status)
	return 0
}

func adminDeleteUser(args []string) int {
	initCLIServices()
	fs := flag.NewFlagSet("delete-user", flag.ContinueOnError)
	idStr := fs.String("id", "", "tenant UUID")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	id, err := uuid.Parse(strings.TrimSpace(*idStr))
	if err != nil {
		fmt.Fprintln(os.Stderr, "delete-user: valid --id is required")
		return 2
	}
	if err := services.Tenants.Delete(context.Background(), id); err != nil {
		fmt.Fprintln(os.Stderr, "delete-user:", err)
		return 1
	}
	fmt.Printf("deleted tenant %s\n", id)
	return 0
}

func adminUsage(args []string) int {
	initCLIServices()
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	idStr := fs.String("id", "", "tenant UUID")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	id, err := uuid.Parse(strings.TrimSpace(*idStr))
	if err != nil {
		fmt.Fprintln(os.Stderr, "usage: valid --id is required")
		return 2
	}
	u, err := services.Tenants.Usage(context.Background(), id)
	if err != nil {
		fmt.Fprintln(os.Stderr, "usage:", err)
		return 1
	}
	fmt.Printf("tenant_id:   %s\nused_bytes:  %d\nquota_bytes: %d\nobjects:     %d\nutilization: %.2f%%\n",
		u.TenantID, u.UsedBytes, u.QuotaBytes, u.ObjectCount, u.UtilizationPercent)
	return 0
}

func adminCreateTenantKey(args []string) int {
	initCLIServices()
	fs := flag.NewFlagSet("create-key", flag.ContinueOnError)
	tenantStr := fs.String("tenant", "", "tenant UUID")
	keyType := fs.String("type", "bearer", "key type: bearer|s3")
	label := fs.String("label", "", "key label")
	scopes := fs.String("scopes", "read,write,delete", "comma-separated scopes")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	tid, err := uuid.Parse(strings.TrimSpace(*tenantStr))
	if err != nil {
		fmt.Fprintln(os.Stderr, "create-key: valid --tenant is required")
		return 2
	}
	k, err := services.Tenants.IssueKey(context.Background(), tid, *keyType, *label, *scopes)
	if err != nil {
		fmt.Fprintln(os.Stderr, "create-key:", err)
		return 1
	}
	if k.Type == "bearer" {
		fmt.Printf("id=%s type=bearer token=%s\n", k.ID, k.Token)
	} else {
		fmt.Printf("id=%s type=s3 access_key_id=%s secret_key=%s\n", k.ID, k.AccessKeyID, k.SecretKey)
	}
	return 0
}

// adminMigrateLegacy moves existing unscoped blobs (not under "users/") into
// users/<tenant_id>/<bucket> while preserving every /blob/{id} URL.
func adminMigrateLegacy(args []string) int {
	initCLIServices()
	fs := flag.NewFlagSet("migrate-legacy", flag.ContinueOnError)
	tenantStr := fs.String("tenant", "", "target tenant UUID")
	dryRun := fs.Bool("dry-run", false, "preview affected objects without moving files or updating DB")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	tid, err := uuid.Parse(strings.TrimSpace(*tenantStr))
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate-legacy: valid --tenant is required")
		return 2
	}
	ctx := context.Background()
	if _, _, err := services.Tenants.GetByID(ctx, tid); err != nil {
		fmt.Fprintln(os.Stderr, "migrate-legacy:", err)
		return 1
	}

	var blobs []models.Blob
	if err := database.DB.WithContext(ctx).
		Where("bucket NOT LIKE ?", "users/%").
		Find(&blobs).Error; err != nil {
		fmt.Fprintln(os.Stderr, "migrate-legacy:", err)
		return 1
	}
	fmt.Printf("found %d legacy blob(s) to migrate to %s (dry_run=%v)\n", len(blobs), auth.TenantPrefix(tid), *dryRun)
	if *dryRun {
		for _, b := range blobs {
			fmt.Printf("  [dry-run] %s: %s -> %s\n", b.ID, b.Bucket, auth.ScopeBucket(&tid, b.Bucket))
		}
		return 0
	}

	driver, err := storage.New("", config.Env)
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate-legacy:", err)
		return 1
	}
	migrated := 0
	for _, b := range blobs {
		newBucket := auth.ScopeBucket(&tid, b.Bucket)
		srcBucket, srcKey := services.BucketKey(b.Path)
		if srcBucket == "" {
			srcBucket = b.Bucket
		}
		if srcKey == "" {
			srcKey = b.Filename
		}
		if err := driver.Move(ctx, srcBucket, srcKey, newBucket, srcKey); err != nil {
			fmt.Fprintf(os.Stderr, "migrate-legacy: failed moving %s: %v\n", b.ID, err)
			return 1
		}
		newPath := newBucket + "/" + srcKey
		if err := database.DB.WithContext(ctx).Model(&models.Blob{}).
			Where("id = ?", b.ID).
			Updates(map[string]any{"bucket": newBucket, "path": newPath}).Error; err != nil {
			fmt.Fprintf(os.Stderr, "migrate-legacy: failed updating DB for %s: %v\n", b.ID, err)
			return 1
		}
		migrated++
	}
	u, _ := services.Tenants.Usage(ctx, tid)
	if u != nil {
		fmt.Printf("migrated %d blob(s); tenant used_bytes=%d objects=%d\n", migrated, u.UsedBytes, u.ObjectCount)
	} else {
		fmt.Printf("migrated %d blob(s)\n", migrated)
	}
	return 0
}
