package core

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
)

type User struct {
	ID         int
	TenantID   int
	Name       string
	Department string
	Roles      []string
}

func LoadUser(ctx context.Context, pool *pgxpool.Pool, userID int) (*User, error) {
	user := &User{}
	err := pool.QueryRow(ctx,
		"SELECT id, tenant_id, name, COALESCE(department,'') FROM core._user WHERE id = $1",
		userID).Scan(&user.ID, &user.TenantID, &user.Name, &user.Department)
	if err != nil {
		return nil, err
	}

	rows, err := pool.Query(ctx,
		"SELECT r.name FROM core.role r JOIN core.user_role ur ON r.id = ur.role_id WHERE ur.user_id = $1",
		userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var roleName string
		if err := rows.Scan(&roleName); err != nil {
			return nil, err
		}
		user.Roles = append(user.Roles, roleName)
	}
	return user, nil
}
