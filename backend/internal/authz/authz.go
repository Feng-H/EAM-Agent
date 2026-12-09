// Package authz answers one question for the whole codebase: which factories may
// this user see? It exists so that question is answered in one place instead of
// being re-derived by hand at every call site (there were 40+ hand-rolled
// `user.FactoryID != workshop.FactoryID` comparisons before this package).
package authz

import (
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"gorm.io/gorm"
)

// Scope is a user's effective factory access.
//
// Unrestricted is true only for admins: they see every factory, including ones
// created after the token was issued, so no ID list is kept for them.
type Scope struct {
	UserID       uint
	Unrestricted bool
	FactoryIDs   []uint
}

// Resolve derives the scope for a user.
//
// Resolution order:
//  1. admin -> unrestricted
//  2. explicit user_factories rows -> that set
//  3. legacy users.factory_id -> that single factory (rows created before
//     multi-factory access existed keep working untouched)
//
// A user with no factory and no grants resolves to an empty scope, which can
// see nothing. That is deliberate: default deny.
func Resolve(user model.User) Scope {
	scope := Scope{UserID: user.ID}

	if user.Role == model.RoleAdmin {
		scope.Unrestricted = true
		return scope
	}

	seen := make(map[uint]bool)
	addID := func(id uint) {
		if id > 0 && !seen[id] {
			seen[id] = true
			scope.FactoryIDs = append(scope.FactoryIDs, id)
		}
	}

	if user.BaseID != nil && *user.BaseID > 0 && repository.DB != nil {
		var baseFactoryIDs []uint
		if err := repository.DB.Model(&model.Factory{}).
			Where("base_id = ?", *user.BaseID).
			Pluck("id", &baseFactoryIDs).Error; err == nil {
			for _, id := range baseFactoryIDs {
				addID(id)
			}
		}
	}

	if ids, err := repository.NewUserFactoryRepository().ListFactoryIDsByUser(user.ID); err == nil {
		for _, id := range ids {
			addID(id)
		}
	}

	if len(scope.FactoryIDs) == 0 && user.FactoryID != nil {
		addID(*user.FactoryID)
	}
	return scope
}

// Allows reports whether the scope covers a factory.
func (s Scope) Allows(factoryID uint) bool {
	if s.Unrestricted {
		return true
	}
	for _, id := range s.FactoryIDs {
		if id == factoryID {
			return true
		}
	}
	return false
}

// AllowsNil reports whether an unscoped request (no factory filter) is allowed.
// Only an unrestricted scope sees "everything"; a scoped user always sees their
// own set, never the whole system.
func (s Scope) AllowsNil() bool {
	return s.Unrestricted
}

// CanAccessFactory is the one-line form used at call sites that already hold a
// model.User. It resolves the scope on each call, so prefer Resolve once per
// request when checking many factories.
func CanAccessFactory(user model.User, factoryID uint) bool {
	return Resolve(user).Allows(factoryID)
}

// FactoryIDs returns the factories this user may filter statistics by. For an
// unrestricted user it returns nil, meaning "no filter".
//
// A scoped user with no factories gets an EMPTY (non-nil) slice, never nil:
// callers universally test `ids != nil` to mean "restrict the query", and nil
// must stay reserved for unrestricted or a factory-less user would silently
// become global — the same hole the Text-to-SQL tool had.
func FactoryIDs(user model.User) []uint {
	scope := Resolve(user)
	if scope.Unrestricted {
		return nil
	}
	if scope.FactoryIDs == nil {
		return []uint{}
	}
	return scope.FactoryIDs
}

// ScopeQuery restricts a query to the user's factory scope on the given column.
// An unrestricted user gets the query back untouched; a scoped user gets
// `column IN (...)`; a user with no factories gets a query that matches nothing.
func ScopeQuery(query *gorm.DB, user model.User, column string) *gorm.DB {
	scope := Resolve(user)
	if scope.Unrestricted {
		return query
	}
	if len(scope.FactoryIDs) == 0 {
		return query.Where("1 = 0")
	}
	return query.Where(column+" IN ?", scope.FactoryIDs)
}
