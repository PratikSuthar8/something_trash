package storage

import (
    "context"
    "fmt"
    "io"
    "log"

    "github.com/minio/minio-go/v7"
    "github.com/minio/minio-go/v7/pkg/credentials"
)

type MinioStorage struct {
    client *minio.Client
    bucket string
}

func NewMinioStorage(endpoint, accessKey, secretKey, bucket string) (*MinioStorage, error) {
    client, err := minio.New(endpoint, &minio.Options{
        Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
        Secure: false,
    })
    if err != nil {
        return nil, fmt.Errorf("minio connect: %w", err)
    }

    ctx := context.Background()
    exists, err := client.BucketExists(ctx, bucket)
    if err != nil {
        return nil, fmt.Errorf("minio bucket check: %w", err)
    }
    if !exists {
        err = client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{})
        if err != nil {
            return nil, fmt.Errorf("minio make bucket: %w", err)
        }
    }
    log.Printf("MinIO storage ready, bucket: %s", bucket)
    return &MinioStorage{client: client, bucket: bucket}, nil
}

func (s *MinioStorage) Upload(ctx context.Context, objectName string, reader io.Reader, size int64, contentType string) (string, error) {
    _, err := s.client.PutObject(ctx, s.bucket, objectName, reader, size, minio.PutObjectOptions{
        ContentType: contentType,
    })
    if err != nil {
        return "", err
    }
    return fmt.Sprintf("minio://%s/%s", s.bucket, objectName), nil
}

func (s *MinioStorage) Download(ctx context.Context, objectName string) (io.Reader, error) {
    obj, err := s.client.GetObject(ctx, s.bucket, objectName, minio.GetObjectOptions{})
    if err != nil {
        return nil, err
    }
    return obj, nil
}
