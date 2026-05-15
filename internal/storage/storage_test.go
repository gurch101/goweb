package storage

import (
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/gurch101/goweb/internal/assert"
)

func TestDiskStoreKeepsKeysInsideRoot(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := DiskStore{Root: root}

	err := store.Put(context.Background(), "../../outside.txt", strings.NewReader("data"))
	assert.Nil(t, err)

	path, err := store.path("../../outside.txt")
	assert.Nil(t, err)
	rel, err := filepath.Rel(root, path)
	assert.Nil(t, err)
	if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		t.Fatalf("path escaped root: %s", path)
	}
}

func TestDiskStoreRespectsCanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := (DiskStore{Root: t.TempDir()}).Put(ctx, "file.txt", strings.NewReader("data"))
	assert.ErrorIs(t, err, context.Canceled)
}

func TestDiskStorePutGetAndPresignedURL(t *testing.T) {
	t.Parallel()

	store := DiskStore{Root: t.TempDir(), BaseURL: "https://cdn.example.com/assets"}
	err := store.Put(context.Background(), "avatars/pat.txt", strings.NewReader("hello"))
	assert.Nil(t, err)

	r, err := store.Get(context.Background(), "avatars/pat.txt")
	assert.Nil(t, err)
	defer func() {
		_ = r.Close()
	}()
	body, err := io.ReadAll(r)
	assert.Nil(t, err)
	assert.Equal(t, string(body), "hello")

	rawURL, err := store.PresignedURL(context.Background(), "avatars/pat.txt", time.Minute)
	assert.Nil(t, err)
	parsed, err := url.Parse(rawURL)
	assert.Nil(t, err)
	assert.Equal(t, parsed.String(), "https://cdn.example.com/assets/avatars/pat.txt")
}

func TestDiskStoreDefaultURLAndGetErrors(t *testing.T) {
	t.Parallel()

	store := DiskStore{Root: t.TempDir()}
	rawURL, err := store.PresignedURL(context.Background(), "avatars/pat pic.txt", time.Minute)
	assert.Nil(t, err)
	assert.Equal(t, rawURL, "/uploads/avatars%2Fpat%20pic.txt")

	_, err = store.Get(context.Background(), "missing.txt")
	assert.NotNil(t, err)

	blockingReader := contextReader{ctx: canceledContext(), r: strings.NewReader("data")}
	_, err = blockingReader.Read(make([]byte, 4))
	assert.ErrorIs(t, err, context.Canceled)
}

func TestDiskStoreUsesDefaultRoot(t *testing.T) {
	t.Parallel()

	cwd := t.TempDir()
	oldwd, err := os.Getwd()
	assert.Nil(t, err)
	t.Cleanup(func() {
		_ = os.Chdir(oldwd)
	})
	err = os.Chdir(cwd)
	assert.Nil(t, err)

	store := DiskStore{}
	err = store.Put(context.Background(), "file.txt", strings.NewReader("data"))
	assert.Nil(t, err)

	_, err = os.Stat(filepath.Join(cwd, "uploads", "file.txt"))
	assert.Nil(t, err)
}

func canceledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestS3StoreDelegatesOperations(t *testing.T) {
	t.Parallel()

	client := &fakeS3Client{body: io.NopCloser(strings.NewReader("object"))}
	presigner := &fakeS3Presigner{url: "https://bucket.example.com/key"}
	store := S3Store{Client: client, Presigner: presigner, Bucket: "bucket"}

	err := store.Put(context.Background(), "key", strings.NewReader("data"))
	assert.Nil(t, err)
	assert.Equal(t, client.putBucket, "bucket")
	assert.Equal(t, client.putKey, "key")

	body, err := store.Get(context.Background(), "key")
	assert.Nil(t, err)
	defer func() {
		_ = body.Close()
	}()
	data, err := io.ReadAll(body)
	assert.Nil(t, err)
	assert.Equal(t, string(data), "object")
	assert.Equal(t, client.getBucket, "bucket")
	assert.Equal(t, client.getKey, "key")

	rawURL, err := store.PresignedURL(context.Background(), "key", 0)
	assert.Nil(t, err)
	assert.Equal(t, rawURL, "https://bucket.example.com/key")
	assert.Equal(t, presigner.key, "key")
	assert.Equal(t, presigner.bucket, "bucket")
	assert.True(t, presigner.expires > 0)
}

func TestS3StorePropagatesErrors(t *testing.T) {
	t.Parallel()

	want := errors.New("s3 failed")
	client := &fakeS3Client{err: want}
	presigner := &fakeS3Presigner{err: want}
	store := S3Store{Client: client, Presigner: presigner, Bucket: "bucket"}

	err := store.Put(context.Background(), "key", strings.NewReader("data"))
	assert.ErrorIs(t, err, want)
	_, err = store.Get(context.Background(), "key")
	assert.ErrorIs(t, err, want)
	_, err = store.PresignedURL(context.Background(), "key", time.Minute)
	assert.ErrorIs(t, err, want)
}

type fakeS3Client struct {
	err       error
	body      io.ReadCloser
	putBucket string
	putKey    string
	getBucket string
	getKey    string
}

func (c *fakeS3Client) PutObject(_ context.Context, input *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	c.putBucket = aws.ToString(input.Bucket)
	c.putKey = aws.ToString(input.Key)
	return &s3.PutObjectOutput{}, c.err
}

func (c *fakeS3Client) GetObject(_ context.Context, input *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	c.getBucket = aws.ToString(input.Bucket)
	c.getKey = aws.ToString(input.Key)
	if c.err != nil {
		return nil, c.err
	}
	return &s3.GetObjectOutput{Body: c.body}, nil
}

type fakeS3Presigner struct {
	err     error
	url     string
	bucket  string
	key     string
	expires time.Duration
}

func (p *fakeS3Presigner) PresignGetObject(_ context.Context, input *s3.GetObjectInput, opts ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	p.bucket = aws.ToString(input.Bucket)
	p.key = aws.ToString(input.Key)
	options := s3.PresignOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	p.expires = options.Expires
	if p.err != nil {
		return nil, p.err
	}
	return &v4.PresignedHTTPRequest{URL: p.url}, nil
}
