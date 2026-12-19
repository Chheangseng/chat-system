package storage

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type ObjectInfo struct {
	Size        int64
	ContentType string
	ETag        string
}

type ObjectStore interface {
	EnsureBucket(ctx context.Context) error
	PresignPut(ctx context.Context, objectKey, contentType string, ttl time.Duration) (string, error)
	PresignGet(ctx context.Context, objectKey, filename string, ttl time.Duration) (string, error)
	Stat(ctx context.Context, objectKey string) (*ObjectInfo, error)
	Delete(ctx context.Context, objectKey string) error
}

type MinIOOptions struct {
	Endpoint       string
	PublicEndpoint string
	AccessKey      string
	SecretKey      string
	Bucket         string
	UseSSL         bool
}

type MinIOStore struct {
	client       *minio.Client
	presign      *minio.Client
	bucket       string
}

func NewMinIOStore(opts MinIOOptions) (*MinIOStore, error) {
	creds := credentials.NewStaticV4(opts.AccessKey, opts.SecretKey, "")
	client, err := minio.New(opts.Endpoint, &minio.Options{
		Creds:  creds,
		Secure: opts.UseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("create minio client: %w", err)
	}

	presign := client
	if opts.PublicEndpoint != "" && opts.PublicEndpoint != opts.Endpoint {
		presign, err = minio.New(opts.PublicEndpoint, &minio.Options{
			Creds:  creds,
			Secure: opts.UseSSL,
			Region: "us-east-1",
		})
		if err != nil {
			return nil, fmt.Errorf("create minio presign client: %w", err)
		}
	}

	return &MinIOStore{
		client:  client,
		presign: presign,
		bucket:  opts.Bucket,
	}, nil
}

func (s *MinIOStore) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("check bucket %s: %w", s.bucket, err)
	}
	if exists {
		return nil
	}
	if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil {
		return fmt.Errorf("create bucket %s: %w", s.bucket, err)
	}
	return nil
}

func (s *MinIOStore) PresignPut(ctx context.Context, objectKey, _ string, ttl time.Duration) (string, error) {
	u, err := s.presign.PresignedPutObject(ctx, s.bucket, objectKey, ttl)
	if err != nil {
		return "", fmt.Errorf("presign put %s: %w", objectKey, err)
	}
	return u.String(), nil
}

func (s *MinIOStore) PresignGet(ctx context.Context, objectKey, filename string, ttl time.Duration) (string, error) {
	reqParams := make(url.Values)
	if filename != "" {
		reqParams.Set("response-content-disposition", fmt.Sprintf("inline; filename=%q", filename))
	}
	u, err := s.presign.PresignedGetObject(ctx, s.bucket, objectKey, ttl, reqParams)
	if err != nil {
		return "", fmt.Errorf("presign get %s: %w", objectKey, err)
	}
	return u.String(), nil
}

func (s *MinIOStore) Stat(ctx context.Context, objectKey string) (*ObjectInfo, error) {
	info, err := s.client.StatObject(ctx, s.bucket, objectKey, minio.StatObjectOptions{})
	if err != nil {
		return nil, err
	}
	return &ObjectInfo{
		Size:        info.Size,
		ContentType: info.ContentType,
		ETag:        info.ETag,
	}, nil
}

func (s *MinIOStore) Delete(ctx context.Context, objectKey string) error {
	return s.client.RemoveObject(ctx, s.bucket, objectKey, minio.RemoveObjectOptions{})
}
