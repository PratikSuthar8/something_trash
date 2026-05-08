package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PolicyEffect string

const (
	Allow PolicyEffect = "allow"
	Deny  PolicyEffect = "deny"
)

type PolicyCondition struct {
	Attribute string `json:"attribute"` // e.g. "department" (record field)
	Operator  string `json:"operator"`  // "equals"
	Value     string `json:"value"`     // "${user.department}" or literal
}

type PolicyDefinition struct {
	Effect     PolicyEffect        `json:"effect"`
	Actions    []string            `json:"actions"`
	Resources  []string            `json:"resources"`
	Conditions []PolicyCondition   `json:"conditions,omitempty"`
}

type PolicyEnforcer struct {
	pool *pgxpool.Pool
}

func NewPolicyEnforcer(pool *pgxpool.Pool) *PolicyEnforcer {
	return &PolicyEnforcer{pool: pool}
}

// GetRowFilters returns a list of SQL WHERE clauses (AND conditions) that must be added
// to a query for the given user, action, and entity.
func (pe *PolicyEnforcer) GetRowFilters(ctx context.Context, user *User, action, entity string) ([]string, error) {
	// Collect all policies applicable to the user's roles
	rows, err := pe.pool.Query(ctx, `
		SELECT p.definition FROM core.policy p
		JOIN core.role_policy rp ON p.id = rp.policy_id
		JOIN core.user_role ur ON rp.role_id = ur.role_id
		WHERE ur.user_id = $1
	`, user.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var filters []string
	for rows.Next() {
		var defJSON []byte
		if err := rows.Scan(&defJSON); err != nil {
			return nil, err
		}
		var def PolicyDefinition
		if err := json.Unmarshal(defJSON, &def); err != nil {
			continue
		}

		if def.Effect != Allow {
			continue
		}
		if !containsAction(def.Actions, action) {
			continue
		}
		if !containsResource(def.Resources, entity) {
			continue
		}

		// Process conditions
		for _, cond := range def.Conditions {
			// Extract user attribute value
			userVal := resolveUserAttribute(user, cond.Value)
			if userVal == "" {
				continue
			}
			switch cond.Operator {
			case "equals":
				filters = append(filters, fmt.Sprintf("%s = '%s'", cond.Attribute, userVal))
			// Future: add more operators
			}
		}
	}
	return filters, nil
}

func resolveUserAttribute(user *User, valueTemplate string) string {
	if strings.HasPrefix(valueTemplate, "${user.") && strings.HasSuffix(valueTemplate, "}") {
		attr := strings.TrimPrefix(valueTemplate, "${user.")
		attr = strings.TrimSuffix(attr, "}")
		switch attr {
		case "department":
			return user.Department
		case "name":
			return user.Name
		// Add more as needed
		}
	}
	// Literal value
	return valueTemplate
}

func containsAction(actions []string, target string) bool {
	for _, a := range actions {
		if a == target || a == "*" {
			return true
		}
	}
	return false
}

func containsResource(resources []string, target string) bool {
	for _, r := range resources {
		if r == target || r == "*" {
			return true
		}
	}
	return false
}
