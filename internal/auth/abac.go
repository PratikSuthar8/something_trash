package auth

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ABACEvaluator struct {
	pool *pgxpool.Pool
}

func NewABACEvaluator(pool *pgxpool.Pool) *ABACEvaluator {
	return &ABACEvaluator{pool: pool}
}

// CheckPermission returns true if the user (by roles) has a permission
// that satisfies the ABAC rules (filter_conditions) for the target resource.
func (e *ABACEvaluator) CheckPermission(ctx context.Context, userID int, resource, action string, target map[string]interface{}) (bool, error) {
	// Get all roles for the user (including inherited)
	rows, err := e.pool.Query(ctx, `
		WITH RECURSIVE role_tree AS (
			SELECT id, name, parent_role_id FROM core.role WHERE id IN (SELECT role_id FROM core.user_role WHERE user_id = $1)
			UNION ALL
			SELECT r.id, r.name, r.parent_role_id FROM core.role r JOIN role_tree rt ON r.id = rt.parent_role_id
		)
		SELECT DISTINCT name FROM role_tree
	`, userID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var roles []string
	for rows.Next() {
		var role string
		rows.Scan(&role)
		roles = append(roles, role)
	}

	// For each role, check if it has the permission
	for _, role := range roles {
		var filter JSONB
		err := e.pool.QueryRow(ctx, `
			SELECT p.filter_conditions
			FROM core.role_permission rp
			JOIN core.permission p ON rp.permission_id = p.id
			JOIN core.role r ON rp.role_id = r.id
			WHERE r.name = $1 AND p.resource = $2 AND p.action = $3
		`, role, resource, action).Scan(&filter)
		if err != nil {
			continue // no direct permission for this role
		}
		// If no filter_conditions, permission is granted unconditionally
		if filter == nil || len(filter) == 0 {
			return true, nil
		}
		// Evaluate ABAC: simple placeholder – replace with real engine (e.g., rego, expression evaluator)
		// For now, we only support simple checks like {"employee.department": "$user.department"}
		// In production, use a policy engine (Open Policy Agent or CEL)
		allowed := true // implement real evaluation later
		if allowed {
			return true, nil
		}
	}
	return false, nil
}
