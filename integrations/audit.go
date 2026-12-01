package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"hw2-user-manager/models"
)

const (
	auditQueueCapacity = 256
	auditUploadTimeout = 3 * time.Second
)

type AuditConfig struct {
	Endpoint  string
	TLS       bool
	AccessKey string
	SecretKey string
	Bucket    string
}

type Audit struct {
	client        *minio.Client
	bucket        string
	pending       chan models.UserChange
	done          chan struct{}
	log           *slog.Logger
	recordFailure func(string)
}

func NewAudit(ctx context.Context, cfg AuditConfig, log *slog.Logger, recordFailure func(string)) (*Audit, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.TLS,
	})
	if err != nil {
		return nil, fmt.Errorf("create S3 client: %w", err)
	}

	exists, err := client.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("check audit bucket: %w", err)
	}
	if !exists {
		err := client.MakeBucket(ctx, cfg.Bucket, minio.MakeBucketOptions{})
		if err != nil && minio.ToErrorResponse(err).Code != "BucketAlreadyOwnedByYou" {
			return nil, fmt.Errorf("create audit bucket: %w", err)
		}
	}

	return &Audit{
		client:        client,
		bucket:        cfg.Bucket,
		pending:       make(chan models.UserChange, auditQueueCapacity),
		done:          make(chan struct{}),
		log:           log,
		recordFailure: recordFailure,
	}, nil
}

func (a *Audit) Publish(event models.UserChange) {
	select {
	case a.pending <- event:
	default:
		a.reportFailure("queue_full", event, nil)
	}
}

func (a *Audit) Run(ctx context.Context) {
	defer close(a.done)
	for event := range a.pending {
		if ctx.Err() != nil {
			return
		}
		if err := a.upload(ctx, event); err != nil {
			a.reportFailure("upload_failed", event, err)
		}
	}
}

// Shutdown must run after the HTTP server has drained its handlers
func (a *Audit) Shutdown(ctx context.Context) error {
	close(a.pending)
	select {
	case <-a.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *Audit) upload(parent context.Context, event models.UserChange) error {
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode audit event: %w", err)
	}

	ctx, cancel := context.WithTimeout(parent, auditUploadTimeout)
	defer cancel()

	key := "events/" + event.OccurredAt.Format("20060102T150405.000000000Z") + "-" + event.ID + ".json"
	_, err = a.client.PutObject(ctx, a.bucket, key, bytes.NewReader(body), int64(len(body)), minio.PutObjectOptions{
		ContentType: "application/json",
	})
	return err
}

func (a *Audit) reportFailure(reason string, event models.UserChange, err error) {
	a.recordFailure(reason)
	a.log.Warn("audit event was not stored in S3",
		"reason", reason,
		"error", err,
		"event_id", event.ID,
		"action", event.Action,
		"user_id", event.UserID,
		"occurred_at", event.OccurredAt,
	)
}
