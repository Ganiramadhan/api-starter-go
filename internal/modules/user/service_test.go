package user

import (
	"context"
	"errors"
	"mime/multipart"
	"strings"
	"testing"
	"time"

	"github.com/ganiramadhan/starter-go/internal/domain"
	"github.com/google/uuid"
)

type fakeRepo struct {
	users     map[uuid.UUID]*domain.User
	updateErr error
	createErr error
}

func newFakeRepo() *fakeRepo { return &fakeRepo{users: map[uuid.UUID]*domain.User{}} }

func (r *fakeRepo) FindAll(_ context.Context, page, limit int, search string) ([]domain.User, int64, error) {
	out := make([]domain.User, 0, len(r.users))
	for _, u := range r.users {
		if search == "" || strings.Contains(u.Name, search) || strings.Contains(u.Email, search) {
			out = append(out, *u)
		}
	}
	return out, int64(len(out)), nil
}

func (r *fakeRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	if u, ok := r.users[id]; ok {
		copy := *u
		return &copy, nil
	}
	return nil, domain.ErrNotFound
}

func (r *fakeRepo) FindByEmail(_ context.Context, email string) (*domain.User, error) {
	for _, u := range r.users {
		if u.Email == email {
			copy := *u
			return &copy, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *fakeRepo) Create(_ context.Context, u *domain.User) error {
	if r.createErr != nil {
		return r.createErr
	}
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	copy := *u
	r.users[u.ID] = &copy
	return nil
}

func (r *fakeRepo) Update(_ context.Context, u *domain.User) error {
	if r.updateErr != nil {
		return r.updateErr
	}
	copy := *u
	r.users[u.ID] = &copy
	return nil
}

func (r *fakeRepo) Delete(_ context.Context, id uuid.UUID, _ time.Time) error {
	delete(r.users, id)
	return nil
}

type fakeStorage struct {
	objects map[string]struct{}
	copyErr error
}

func newFakeStorage() *fakeStorage { return &fakeStorage{objects: map[string]struct{}{}} }

func (s *fakeStorage) put(key string) { s.objects[key] = struct{}{} }
func (s *fakeStorage) has(key string) bool {
	_, ok := s.objects[key]
	return ok
}

func (s *fakeStorage) Upload(ctx context.Context, file *multipart.FileHeader, folder string) (string, error) {
	key := folder + "/upload-" + uuid.New().String() + ".png"
	s.put(key)
	return key, nil
}

func (s *fakeStorage) PresignedURL(ctx context.Context, objectKey string, ttl time.Duration) (string, error) {
	if objectKey == "" {
		return "", nil
	}
	return "https://example.test/" + objectKey + "?sig=x", nil
}

func (s *fakeStorage) Copy(ctx context.Context, src, dst string) error {
	if s.copyErr != nil {
		return s.copyErr
	}
	if !s.has(src) {
		return errors.New("src not found")
	}
	s.put(dst)
	return nil
}

func (s *fakeStorage) Delete(ctx context.Context, key string) error {
	delete(s.objects, key)
	return nil
}

func newSvc() (*fakeRepo, *fakeStorage, Service) {
	repo := newFakeRepo()
	st := newFakeStorage()
	return repo, st, NewService(repo, st)
}

func TestService_Create_PromotesPhoto(t *testing.T) {
	repo, st, svc := newSvc()
	st.put("temp/users/owner/avatar-abcd.png")

	resp, err := svc.Create(context.Background(), CreateInput{
		Name: "John", Email: "john@example.com", Password: "secret123",
		Photo: "temp/users/owner/avatar-abcd.png",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.HasPrefix(resp.Photo, "users/") {
		t.Errorf("photo not promoted: %q", resp.Photo)
	}
	if st.has("temp/users/owner/avatar-abcd.png") {
		t.Error("temp object should be moved")
	}
	if !st.has(resp.Photo) {
		t.Error("permanent object should exist")
	}
	if resp.PhotoURL == "" {
		t.Error("expected presigned URL")
	}
	if _, ok := repo.users[resp.ID]; !ok {
		t.Error("user not persisted")
	}
}

func TestService_Create_RollbackPhotoOnDBError(t *testing.T) {
	repo, st, svc := newSvc()
	st.put("temp/users/owner/avatar-abcd.png")
	repo.createErr = errors.New("db down")

	_, err := svc.Create(context.Background(), CreateInput{
		Name: "John", Email: "john@example.com", Password: "secret123",
		Photo: "temp/users/owner/avatar-abcd.png",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	for k := range st.objects {
		if strings.HasPrefix(k, "users/") {
			t.Errorf("promoted object %q should have been rolled back", k)
		}
	}
	if !st.has("temp/users/owner/avatar-abcd.png") {
		t.Fatal("failed create removed temporary upload")
	}
}

func TestService_Create_DuplicateEmail(t *testing.T) {
	repo, _, svc := newSvc()
	repo.users[uuid.New()] = &domain.User{Email: "dup@example.com", Name: "X", Password: "x", Role: "user"}

	_, err := svc.Create(context.Background(), CreateInput{
		Name: "Y", Email: "dup@example.com", Password: "secret123",
	})
	if !errors.Is(err, domain.ErrAlreadyExists) {
		t.Fatalf("err = %v, want ErrAlreadyExists", err)
	}
}

func TestService_RejectsUnownedPermanentPhoto(t *testing.T) {
	_, _, svc := newSvc()
	if _, err := svc.Create(context.Background(), CreateInput{Photo: "users/another/photo.png"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("create accepted permanent photo: %v", err)
	}
	if _, err := svc.Create(context.Background(), CreateInput{Photo: "temp/users/../another.png"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("create accepted invalid temporary key: %v", err)
	}
	id := uuid.New()
	// The service must reject cross-user permanent keys even for admin routes.
	repo, _, svc := newSvc()
	repo.users[id] = &domain.User{ID: id, Email: "owner@example.com", Photo: "users/" + id.String() + "/original.png"}
	if _, err := svc.Update(context.Background(), id, UpdateInput{Photo: "users/another/photo.png"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("update accepted foreign permanent photo: %v", err)
	}
}

func TestService_Update_PromotesAndDeletesOldPhoto(t *testing.T) {
	repo, st, svc := newSvc()
	id := uuid.New()
	st.put("users/" + id.String() + "/old.png")
	repo.users[id] = &domain.User{
		ID: id, Name: "Old", Email: "old@example.com", Password: "x", Role: "user",
		Photo: "users/" + id.String() + "/old.png",
	}
	st.put("temp/users/owner/avatar-new.png")

	resp, err := svc.Update(context.Background(), id, UpdateInput{
		Name: "New", Photo: "temp/users/owner/avatar-new.png",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if resp.Name != "New" {
		t.Errorf("name = %q", resp.Name)
	}
	if !strings.HasPrefix(resp.Photo, "users/") || !strings.HasSuffix(resp.Photo, "avatar-new.png") {
		t.Errorf("photo = %q", resp.Photo)
	}
	if st.has("users/" + id.String() + "/old.png") {
		t.Error("old photo should be deleted")
	}
	if st.has("temp/users/owner/avatar-new.png") {
		t.Error("temp photo should be moved")
	}
}

func TestService_Update_RollbackPhotoOnDBError(t *testing.T) {
	repo, st, svc := newSvc()
	id := uuid.New()
	repo.users[id] = &domain.User{ID: id, Name: "X", Email: "x@example.com", Password: "p", Role: "user"}
	st.put("temp/users/owner/avatar-new.png")
	repo.updateErr = errors.New("db down")

	_, err := svc.Update(context.Background(), id, UpdateInput{
		Photo: "temp/users/owner/avatar-new.png",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	for k := range st.objects {
		if strings.HasPrefix(k, "users/") {
			t.Errorf("promoted object %q should have been rolled back", k)
		}
	}
	if !st.has("temp/users/owner/avatar-new.png") {
		t.Fatal("failed update removed temporary upload")
	}
}

func TestService_Update_IdentityChangesAdvanceTokenVersion(t *testing.T) {
	repo, _, svc := newSvc()
	id := uuid.New()
	repo.users[id] = &domain.User{ID: id, Name: "User", Email: "old@example.com", Role: "user"}
	if _, err := svc.Update(context.Background(), id, UpdateInput{Role: "admin", Email: "new@example.com"}); err != nil {
		t.Fatal(err)
	}
	firstVersion := repo.users[id].TokenVersion
	if firstVersion == 0 {
		t.Fatal("identity change did not revoke tokens")
	}
	if _, err := svc.Update(context.Background(), id, UpdateInput{Role: "user", Email: "old@example.com"}); err != nil {
		t.Fatal(err)
	}
	if repo.users[id].TokenVersion <= firstVersion {
		t.Fatal("reverting identity reused an earlier token version")
	}
}

func TestService_DeletePhoto(t *testing.T) {
	repo, st, svc := newSvc()
	id := uuid.New()
	key := "users/" + id.String() + "/x.png"
	st.put(key)
	repo.users[id] = &domain.User{ID: id, Name: "X", Email: "x@example.com", Password: "p", Role: "user", Photo: key}

	resp, err := svc.DeletePhoto(context.Background(), id)
	if err != nil {
		t.Fatalf("delete photo: %v", err)
	}
	if resp.Photo != "" {
		t.Errorf("photo = %q, want empty", resp.Photo)
	}
	if st.has(key) {
		t.Error("storage object should be removed")
	}
	if repo.users[id].Photo != "" {
		t.Error("repo user photo should be cleared")
	}
}

func TestService_List_DefaultsAndSearch(t *testing.T) {
	repo, _, svc := newSvc()
	for i := 0; i < 3; i++ {
		uid := uuid.New()
		repo.users[uid] = &domain.User{ID: uid, Name: "User", Email: "u@example.com", Role: "user", Password: "x"}
	}

	out, meta, err := svc.List(context.Background(), 0, 0, "")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(out) != 3 {
		t.Errorf("got %d users", len(out))
	}
	if meta.Page != 1 || meta.Limit != 10 {
		t.Errorf("defaults wrong: page=%d limit=%d", meta.Page, meta.Limit)
	}
}

func TestDeletePhotoPreservesObjectOnDatabaseFailure(t *testing.T) {
	repo, st, svc := newSvc()
	id := uuid.New()
	key := "users/" + id.String() + "/photo.png"
	repo.users[id] = &domain.User{ID: id, Photo: key}
	st.put(key)
	repo.updateErr = errors.New("database unavailable")
	if _, err := svc.DeletePhoto(context.Background(), id); err == nil {
		t.Fatal("expected database failure")
	}
	if !st.has(key) || repo.users[id].Photo != key {
		t.Fatal("failed update removed the existing photo")
	}
}
