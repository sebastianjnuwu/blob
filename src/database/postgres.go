package database

import (
	"os"
	"time"

	"blob/src/lib/logger"
	"blob/src/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var DB *gorm.DB

// maxConnectAttempts limita quantas vezes tentamos abrir a conexão no boot.
// Depois disso o processo sai com erro para que o Docker reinicie o container,
// em vez de ficar no ar com o banco fechado e responder 404 para tudo.
const maxConnectAttempts = 30

func Postgres() {
	dsn := os.Getenv("BLOB_DATABASE_URL")
	if dsn == "" {
		logger.Database.Error("BLOB_DATABASE_URL environment variable is not set")
		os.Exit(1)
	}

	for attempt := 1; attempt <= maxConnectAttempts; attempt++ {
		db, err := openPostgres(dsn)
		if err == nil {
			DB = db
			logger.Database.Info("Connected successfully.")
			return
		}

		logger.Database.Error("connection attempt %d/%d failed: %v", attempt, maxConnectAttempts, err)
		if attempt < maxConnectAttempts {
			// Backoff crescente com teto de 5s: cobre o tempo do Postgres
			// reiniciar sem martelar o banco a cada milissegundo.
			delay := time.Duration(attempt) * time.Second
			if delay > 5*time.Second {
				delay = 5 * time.Second
			}
			time.Sleep(delay)
		}
	}

	logger.Database.Error("could not connect after %d attempts; exiting so the container restarts", maxConnectAttempts)
	os.Exit(1)
}

func openPostgres(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		SkipDefaultTransaction: true,
		PrepareStmt:            true,
	})
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	// Pool sizing avoids constant TCP/TLS reconnects under concurrency
	// (Go's default MaxIdleConns=2 causes latency spikes) and recycles stale
	// connections before NAT/proxy timeouts.
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		return nil, err
	}

	if err := db.AutoMigrate(&models.Tenant{}, &models.Blob{}, &models.MultipartUpload{}, &models.ApiKey{}, &models.Setting{}, &models.SignedURLGrant{}); err != nil {
		sqlDB.Close()
		return nil, err
	}

	backfillBlobTenantIDs(db)

	return db, nil
}

// backfillBlobTenantIDs populates blobs.tenant_id for any existing rows stored
// under "users/<uuid>/..." that predate the explicit tenant_id column.
func backfillBlobTenantIDs(db *gorm.DB) {
	var rows []struct {
		ID     string
		Bucket string
	}
	if err := db.Model(&models.Blob{}).
		Select("id, bucket").
		Where("tenant_id IS NULL AND bucket LIKE ?", "users/%").
		Limit(5000).
		Scan(&rows).Error; err != nil || len(rows) == 0 {
		return
	}
	for _, r := range rows {
		rest := r.Bucket[len("users/"):]
		if idx := indexByte(rest, '/'); idx >= 0 {
			rest = rest[:idx]
		}
		if len(rest) == 36 {
			_ = db.Model(&models.Blob{}).Where("id = ? AND tenant_id IS NULL", r.ID).Update("tenant_id", rest).Error
		}
	}
}

func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}
