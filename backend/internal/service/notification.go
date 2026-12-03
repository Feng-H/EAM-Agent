package service

import (
	"time"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
)

// EventWebhookHook bridges domain notifications to external webhook delivery
// (registered in main.go so internal/service stays decoupled from internal/agent).
type EventWebhookHook func(eventType string, targetID uint, context map[string]interface{})

var eventWebhookHook EventWebhookHook

// SetEventWebhookHook registers the outbound webhook hook for domain events.
func SetEventWebhookHook(fn EventWebhookHook) {
	eventWebhookHook = fn
}

// NotificationService manages persisted in-app notifications.
type NotificationService struct{}

func NewNotificationService() *NotificationService {
	return &NotificationService{}
}

func (s *NotificationService) dispatchWebhook(nType string, targetID uint, factoryID uint, title, content string) {
	if eventWebhookHook == nil || nType == "" {
		return
	}
	ctx := map[string]interface{}{
		"factory_id": factoryID,
		"title":      title,
		"summary":    content,
	}
	go eventWebhookHook(nType, targetID, ctx)
}

func (s *NotificationService) CreateForUsers(userIDs []uint, title, content, nType, targetType string, targetID uint, link string) {
	if repository.DB == nil || len(userIDs) == 0 {
		return
	}
	seen := make(map[uint]bool, len(userIDs))
	for _, uid := range userIDs {
		if uid == 0 || seen[uid] {
			continue
		}
		seen[uid] = true
		_ = repository.DB.Create(&model.Notification{
			UserID:     uid,
			Title:      title,
			Content:    content,
			Type:       nType,
			TargetType: targetType,
			TargetID:   targetID,
			Link:       link,
		}).Error
	}
}

func (s *NotificationService) NotifyFactoryRole(factoryID uint, roles []model.UserRole, title, content, nType, targetType string, targetID uint, link string) {
	if repository.DB == nil || factoryID == 0 || len(roles) == 0 {
		return
	}
	var userIDs []uint
	repository.DB.Model(&model.User{}).
		Where("is_active = ? AND role IN ?", true, roles).
		Where("factory_id = ? OR id IN (SELECT user_id FROM user_factories WHERE factory_id = ?) OR base_id IN (SELECT base_id FROM factories WHERE id = ?)", factoryID, factoryID, factoryID).
		Pluck("id", &userIDs)
	s.CreateForUsers(userIDs, title, content, nType, targetType, targetID, link)
	s.dispatchWebhook(nType, targetID, factoryID, title, content)
}

func (s *NotificationService) ListByUser(userID uint, unreadOnly bool, limit int) ([]model.Notification, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var items []model.Notification
	q := repository.DB.Where("user_id = ?", userID)
	if unreadOnly {
		q = q.Where("is_read = ?", false)
	}
	err := q.Order("created_at DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *NotificationService) UnreadCount(userID uint) (int64, error) {
	var count int64
	err := repository.DB.Model(&model.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Count(&count).Error
	return count, err
}

func (s *NotificationService) MarkRead(id, userID uint) error {
	now := time.Now()
	return repository.DB.Model(&model.Notification{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(map[string]interface{}{"is_read": true, "read_at": &now}).Error
}

func (s *NotificationService) MarkAllRead(userID uint) error {
	now := time.Now()
	return repository.DB.Model(&model.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Updates(map[string]interface{}{"is_read": true, "read_at": &now}).Error
}
