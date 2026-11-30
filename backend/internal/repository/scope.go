package repository

import "strings"

// FactoryScope is the set of factory ids a query is limited to.
//
//	 nil           -> no limit (admin, or statistics across everything)
//	 empty, non-nil -> no access: the query must match nothing (default deny)
//	 N ids         -> match those factories
//
// The distinction between nil and empty matters: a scoped user with no grants
// must not silently become "unfiltered".
type FactoryScope []uint

// Clause returns an SQL fragment to append to a WHERE clause plus its args.
// column must be a qualified, caller-controlled identifier (never user input).
func (s FactoryScope) Clause(column string) (string, []interface{}) {
	if s == nil {
		return "", nil
	}
	ids := make([]uint, 0, len(s))
	for _, id := range s {
		if id > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return " AND 1 = 0", nil
	}
	return " AND " + column + " IN (?)", []interface{}{ids}
}

// Column returns a bare fragment for queries joined with WHERE 1=1.
func (s FactoryScope) Column(column string) (string, []interface{}) {
	clause, args := s.Clause(column)
	return strings.TrimPrefix(clause, " AND "), args
}

// IsUnrestricted reports whether the scope covers everything.
func (s FactoryScope) IsUnrestricted() bool { return s == nil }
