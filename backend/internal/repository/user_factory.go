package repository

import (
	"github.com/ems/backend/internal/model"
	"gorm.io/gorm"
)

// UserFactoryRepository grants and queries per-user factory access.
type UserFactoryRepository struct{}

func NewUserFactoryRepository() *UserFactoryRepository {
	return &UserFactoryRepository{}
}

// ListFactoryIDsByUser returns the factory ids explicitly granted to a user.
func (r *UserFactoryRepository) ListFactoryIDsByUser(userID uint) ([]uint, error) {
	var ids []uint
	err := DB.Model(&model.UserFactory{}).
		Where("user_id = ?", userID).
		Order("factory_id").
		Pluck("factory_id", &ids).Error
	return ids, err
}

// ReplaceForUser sets a user's factory grants to exactly factoryIDs.
// Existing grants not in the list are removed, so the caller's list is the
// whole truth for that user.
func (r *UserFactoryRepository) ReplaceForUser(userID uint, factoryIDs []uint) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&model.UserFactory{}).Error; err != nil {
			return err
		}
		seen := make(map[uint]bool, len(factoryIDs))
		for _, factoryID := range factoryIDs {
			if factoryID == 0 || seen[factoryID] {
				continue
			}
			seen[factoryID] = true
			grant := model.UserFactory{UserID: userID, FactoryID: factoryID}
			if err := tx.Create(&grant).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// BackfillFromPrimaryFactory copies users.factory_id into user_factories for
// every user that has a primary factory and no explicit grants yet. Safe to run
// on every startup: it only fills gaps, never overwrites.
//
// db is passed explicitly because startup calls this before repository.Init
// wires the package-level DB (that happens in the handler init).
func (r *UserFactoryRepository) BackfillFromPrimaryFactory(db *gorm.DB) (int64, error) {
	var users []model.User
	if err := db.Where("factory_id IS NOT NULL").Find(&users).Error; err != nil {
		return 0, err
	}

	var created int64
	for _, u := range users {
		var count int64
		if err := db.Model(&model.UserFactory{}).Where("user_id = ?", u.ID).Count(&count).Error; err != nil {
			return created, err
		}
		if count > 0 {
			continue
		}
		grant := model.UserFactory{UserID: u.ID, FactoryID: *u.FactoryID}
		if err := db.Create(&grant).Error; err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}
