package store

import "strings"

// MaxPageLimit caps explicit limit query values on list endpoints.
const MaxPageLimit = 200

// NormalizePage clamps offset and optional limit. Limit <= 0 means unlimited.
func NormalizePage(limit, offset int) (int, int) {
	if offset < 0 {
		offset = 0
	}
	if limit < 0 {
		limit = 0
	}
	if limit > MaxPageLimit {
		limit = MaxPageLimit
	}
	return limit, offset
}

// appendTeamACL adds a team visibility predicate for non-admin viewers.
// col is the team_id column (e.g. "c.team_id" or "a.team_id").
func appendTeamACL(q string, args []any, apply bool, teamIDs []int64, col string) (string, []any) {
	if !apply {
		return q, args
	}
	q += ` AND (` + col + ` IS NULL`
	if len(teamIDs) > 0 {
		placeholders := make([]string, len(teamIDs))
		for i, id := range teamIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		q += ` OR ` + col + ` IN (` + strings.Join(placeholders, ",") + `)`
	}
	q += `)`
	return q, args
}

func appendLimitOffset(q string, args []any, limit, offset int) (string, []any) {
	if limit > 0 {
		q += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)
	}
	return q, args
}
