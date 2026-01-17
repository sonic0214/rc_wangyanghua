package repository

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"notify-service/internal/model"
)

func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Message{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestMessageRepoCreateAndFind(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMessageRepo(db)

	payload, _ := json.Marshal(map[string]interface{}{"k": "v"})
	msg := &model.Message{
		MessageID: "msg_1",
		BizID:     "biz_1",
		Provider:  "provider-a",
		Payload:   datatypes.JSON(payload),
		Status:    model.StatusPending,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := repo.Create(msg); err != nil {
		t.Fatalf("create error: %v", err)
	}

	found, err := repo.FindByBizIDAndProvider("biz_1", "provider-a")
	if err != nil {
		t.Fatalf("find error: %v", err)
	}
	if found == nil {
		t.Fatal("expected message, got nil")
	}
	if found.MessageID != "msg_1" {
		t.Fatalf("expected message_id msg_1, got %s", found.MessageID)
	}

	missing, err := repo.FindByBizIDAndProvider("biz_missing", "provider-a")
	if err != nil {
		t.Fatalf("find missing error: %v", err)
	}
	if missing != nil {
		t.Fatal("expected nil for missing message")
	}
}

func TestMessageRepoCreateDuplicate(t *testing.T) {
	db := setupTestDB(t)
	repo := NewMessageRepo(db)

	payload, _ := json.Marshal(map[string]interface{}{"k": "v"})
	msg := &model.Message{
		MessageID: "msg_1",
		BizID:     "biz_dup",
		Provider:  "provider-a",
		Payload:   datatypes.JSON(payload),
		Status:    model.StatusPending,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := repo.Create(msg); err != nil {
		t.Fatalf("create error: %v", err)
	}

	dup := &model.Message{
		MessageID: "msg_2",
		BizID:     "biz_dup",
		Provider:  "provider-a",
		Payload:   datatypes.JSON(payload),
		Status:    model.StatusPending,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := repo.Create(dup); err == nil {
		t.Fatal("expected duplicate error")
	} else if err != ErrDuplicate {
		t.Fatalf("expected ErrDuplicate, got %v", err)
	}
}
