package graphql

import (
	"context"
	"fmt"
	"log"
	"strings"

	gql "github.com/graphql-go/graphql"
	"github.com/innowebix/innowebix/internal/core"
	"github.com/innowebix/innowebix/internal/event"
	"github.com/innowebix/innowebix/internal/worker"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Builder struct {
	cachedSchema gql.Schema
	lastEpoch   int64 // epoch when cachedSchema was built
	pool       *pgxpool.Pool
	cache      *core.MetadataCache
	enforcer   *core.PolicyEnforcer
	hookClient *worker.Client
	publisher  *event.Publisher
}

func NewBuilder(pool *pgxpool.Pool, cache *core.MetadataCache, enforcer *core.PolicyEnforcer, hookClient *worker.Client, publisher *event.Publisher) *Builder {
	return &Builder{pool: pool, cache: cache, enforcer: enforcer, hookClient: hookClient, publisher: publisher, lastEpoch: -1}
	// NewBuilder called above
}

func (b *Builder) BuildSchema() (gql.Schema, error) {
    graph := b.cache.Get()
    if graph == nil {
        return gql.Schema{}, fmt.Errorf("metadata not loaded")
    }
    // Return cached schema if epoch hasn't changed
    if b.lastEpoch > 0 && b.cachedSchema.QueryType() != nil && b.lastEpoch == graph.LoadedAt.Unix() {
        return b.cachedSchema, nil
    }
	types := make(map[string]*gql.Object)
	inputTypes := make(map[string]*gql.InputObject)
	queryFields := gql.Fields{}
	mutationFields := gql.Fields{}

	for _, entity := range graph.Entities {
		objType := b.buildObjectType(entity)
		types[entity.Name] = objType
		var inputType *gql.InputObject
		if len(entity.Fields) > 0 {
			inputType = b.buildInputType(entity)
			if inputType != nil {
				inputTypes[entity.Name] = inputType
			}
		}
		queryFields[entity.Name] = &gql.Field{
			Type:    objType,
			Args:    gql.FieldConfigArgument{"id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.ID)}},
			Resolve: b.makeGetResolver(entity),
		}
		listName := entity.Name + "_list"
		queryFields[listName] = &gql.Field{
			Type: gql.NewList(objType),
			Args: gql.FieldConfigArgument{
				"limit":    &gql.ArgumentConfig{Type: gql.Int},
				"offset":   &gql.ArgumentConfig{Type: gql.Int},
				"order_by": &gql.ArgumentConfig{Type: gql.String},
			},
			Resolve: b.makeListResolver(entity),
		}
		if inputType != nil {
			mutationFields["create_"+entity.Name] = &gql.Field{
				Type:    objType,
				Args:    gql.FieldConfigArgument{"input": &gql.ArgumentConfig{Type: gql.NewNonNull(inputType)}},
				Resolve: b.makeCreateResolver(entity),
			}
			mutationFields["update_"+entity.Name] = &gql.Field{
				Type: objType,
				Args: gql.FieldConfigArgument{
					"id":    &gql.ArgumentConfig{Type: gql.NewNonNull(gql.ID)},
					"input": &gql.ArgumentConfig{Type: gql.NewNonNull(inputType)},
				},
				Resolve: b.makeUpdateResolver(entity),
			}
		}
		mutationFields["delete_"+entity.Name] = &gql.Field{
			Type:    gql.ID,
			Args:    gql.FieldConfigArgument{"id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.ID)}},
			Resolve: b.makeDeleteResolver(entity),
		}
	}

	// ---- Custom non-generated queries ----

	// 1. employee_reports (org chart)
	if empType, ok := types["employee"]; ok {
		queryFields["employee_reports"] = &gql.Field{
			Type: gql.NewList(empType),
			Args: gql.FieldConfigArgument{
				"id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.ID)},
			},
			Resolve: func(p gql.ResolveParams) (interface{}, error) {
				empID, _ := p.Args["id"].(string)
				tenantID, _ := b.getTenantID(p)
				columns := b.columnList(graph.Entities["employee"])
				query := "SELECT " + strings.Join(columns, ", ") + " FROM hcm.employee WHERE manager_id = $1 AND tenant_id = $2"
				rows, err := b.pool.Query(context.Background(), query, empID, tenantID)
				if err != nil {
					return nil, err
				}
				defer rows.Close()
				var results []map[string]interface{}
				for rows.Next() {
					vals := b.makeScanDest(len(columns))
					if err := rows.Scan(vals...); err != nil {
						return nil, err
					}
					r := b.buildResultMap(columns, vals)
					results = append(results, r)
				}
				return results, nil
			},
		}
	}

	// 2. team_absences (manager's team leave)
	if lrType, ok := types["leave_request"]; ok {
		queryFields["team_absences"] = &gql.Field{
			Type: gql.NewList(lrType),
			Args: gql.FieldConfigArgument{
				"manager_id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.Int)},
				"start_date": &gql.ArgumentConfig{Type: gql.String},
				"end_date":   &gql.ArgumentConfig{Type: gql.String},
			},
			Resolve: func(p gql.ResolveParams) (interface{}, error) {
				managerID, _ := p.Args["manager_id"].(int)
				startDate, _ := p.Args["start_date"].(string)
				endDate, _ := p.Args["end_date"].(string)
				rows, err := b.pool.Query(context.Background(),
					`SELECT lr.id, lr.employee_id, lr.start_date, lr.end_date, lr.duration_days, lr.status
					 FROM hcm.leave_request lr
					 JOIN hcm.employee e ON lr.employee_id = e.id
					 WHERE e.manager_id = $1
					   AND ( $2::date IS NULL OR lr.start_date >= $2::date )
					   AND ( $3::date IS NULL OR lr.end_date <= $3::date )
					 ORDER BY lr.start_date`, managerID, startDate, endDate)
				if err != nil {
					return nil, err
				}
				defer rows.Close()
				var results []map[string]interface{}
				for rows.Next() {
					var id, empID int
					var sDate, eDate, status string
					var dur float64
					rows.Scan(&id, &empID, &sDate, &eDate, &dur, &status)
					results = append(results, map[string]interface{}{
						"id": id, "employee_id": empID, "start_date": sDate,
						"end_date": eDate, "duration_days": dur, "status": status,
					})
				}
				return results, nil
			},
		}
	}

	// 3 & 4. Manager self-service (my_team_leave_requests, my_team_timesheets)
	if _, ok := types["employee"]; ok {
		if lrType, ok := types["leave_request"]; ok {
			queryFields["my_team_leave_requests"] = &gql.Field{
				Type: gql.NewList(lrType),
				Args: gql.FieldConfigArgument{
					"status": &gql.ArgumentConfig{Type: gql.String},
				},
				Resolve: func(p gql.ResolveParams) (interface{}, error) {
					user := getUserFromContext(p.Context)
					if user == nil {
						return nil, fmt.Errorf("not authenticated")
					}
					var mgrEmpID int
					err := b.pool.QueryRow(context.Background(),
						"SELECT id FROM hcm.employee WHERE user_id = $1 AND tenant_id = $2", user.ID, user.TenantID).Scan(&mgrEmpID)
					if err != nil {
						return nil, fmt.Errorf("no employee linked to user")
					}
					status, _ := p.Args["status"].(string)
					query := `SELECT lr.id, lr.employee_id, lr.start_date, lr.end_date, lr.duration_days, lr.status
							  FROM hcm.leave_request lr
							  JOIN hcm.employee e ON lr.employee_id = e.id
							  WHERE e.manager_id = $1`
					args := []interface{}{mgrEmpID}
					if status != "" {
						query += " AND lr.status = $2"
						args = append(args, status)
					}
					query += " ORDER BY lr.start_date"
					rows, err := b.pool.Query(context.Background(), query, args...)
					if err != nil {
						return nil, err
					}
					defer rows.Close()
					var results []map[string]interface{}
					for rows.Next() {
						var id, empID int
						var sDate, eDate, stat string
						var dur float64
						rows.Scan(&id, &empID, &sDate, &eDate, &dur, &stat)
						results = append(results, map[string]interface{}{
							"id": id, "employee_id": empID, "start_date": sDate, "end_date": eDate,
							"duration_days": dur, "status": stat,
						})
					}
					return results, nil
				},
			}
		}

		if tsType, ok := types["timesheet"]; ok {
			queryFields["my_team_timesheets"] = &gql.Field{
				Type: gql.NewList(tsType),
				Args: gql.FieldConfigArgument{
					"status": &gql.ArgumentConfig{Type: gql.String},
				},
				Resolve: func(p gql.ResolveParams) (interface{}, error) {
					user := getUserFromContext(p.Context)
					if user == nil {
						return nil, fmt.Errorf("not authenticated")
					}
					var mgrEmpID int
					err := b.pool.QueryRow(context.Background(),
						"SELECT id FROM hcm.employee WHERE user_id = $1 AND tenant_id = $2", user.ID, user.TenantID).Scan(&mgrEmpID)
					if err != nil {
						return nil, nil
					}
					status, _ := p.Args["status"].(string)
					query := `SELECT t.id, t.employee_id, t.date, t.hours, t.description, t.status
							  FROM hcm.timesheet t
							  JOIN hcm.employee e ON t.employee_id = e.id
							  WHERE e.manager_id = $1`
					args := []interface{}{mgrEmpID}
					if status != "" {
						query += " AND t.status = $2"
						args = append(args, status)
					}
					query += " ORDER BY t.date"
					rows, err := b.pool.Query(context.Background(), query, args...)
					if err != nil {
						return nil, err
					}
					defer rows.Close()
					var results []map[string]interface{}
					for rows.Next() {
						var id, empID int
						var date, desc, stat string
						var hours float64
						rows.Scan(&id, &empID, &date, &hours, &desc, &stat)
						results = append(results, map[string]interface{}{
							"id": id, "employee_id": empID, "date": date, "hours": hours,
							"description": desc, "status": stat,
						})
					}
					return results, nil
				},
			}
		}
	}

	// 5. my_leave_requests (employee self-service)
	if _, ok := types["employee"]; ok {
		if lrType, ok := types["leave_request"]; ok {
			queryFields["my_leave_requests"] = &gql.Field{
				Type: gql.NewList(lrType),
				Args: gql.FieldConfigArgument{
					"limit":  &gql.ArgumentConfig{Type: gql.Int},
					"offset": &gql.ArgumentConfig{Type: gql.Int},
				},
				Resolve: func(p gql.ResolveParams) (interface{}, error) {
					user := getUserFromContext(p.Context)
					if user == nil {
						return nil, fmt.Errorf("not authenticated")
					}
					var empID int
					err := b.pool.QueryRow(context.Background(),
						"SELECT id FROM hcm.employee WHERE user_id = $1 AND tenant_id = $2", user.ID, user.TenantID).Scan(&empID)
					if err != nil {
						return nil, fmt.Errorf("no employee linked to user")
					}
					columns := b.columnList(graph.Entities["leave_request"])
					query := "SELECT " + strings.Join(columns, ", ") + " FROM hcm.leave_request WHERE employee_id = $1"
					args := []interface{}{empID}
					if limit, ok := p.Args["limit"].(int); ok && limit > 0 {
						query += fmt.Sprintf(" LIMIT %d", limit)
					}
					if offset, ok := p.Args["offset"].(int); ok && offset > 0 {
						query += fmt.Sprintf(" OFFSET %d", offset)
					}
					rows, err := b.pool.Query(context.Background(), query, args...)
					if err != nil {
						return nil, err
					}
					defer rows.Close()
					var results []map[string]interface{}
					for rows.Next() {
						vals := b.makeScanDest(len(columns))
						rows.Scan(vals...)
						results = append(results, b.buildResultMap(columns, vals))
					}
					return results, nil
				},
			}
		}
	}

	// 6. search_employees (full-text search)
	if empType, ok := types["employee"]; ok {
		queryFields["search_employees"] = &gql.Field{
			Type: gql.NewList(empType),
			Args: gql.FieldConfigArgument{
				"query": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.String)},
				"limit": &gql.ArgumentConfig{Type: gql.Int},
			},
			Resolve: func(p gql.ResolveParams) (interface{}, error) {
				searchQuery, _ := p.Args["query"].(string)
				limit, _ := p.Args["limit"].(int)
				if limit == 0 {
					limit = 20
				}
				columns := b.columnList(graph.Entities["employee"])
				query := fmt.Sprintf("SELECT %s FROM hcm.employee WHERE search_vector @@ plainto_tsquery('english', $1) LIMIT $2", strings.Join(columns, ", "))
				rows, err := b.pool.Query(context.Background(), query, searchQuery, limit)
				if err != nil {
					return nil, err
				}
				defer rows.Close()
				var results []map[string]interface{}
				for rows.Next() {
					vals := b.makeScanDest(len(columns))
					rows.Scan(vals...)
					results = append(results, b.buildResultMap(columns, vals))
				}
				return results, nil
			},
		}
	}

	// employee_hierarchy (recursive org tree)
	if empType, ok := types["employee"]; ok {
		queryFields["employee_hierarchy"] = &gql.Field{
			Type: gql.NewList(empType),
			Args: gql.FieldConfigArgument{
				"root_id":   &gql.ArgumentConfig{Type: gql.NewNonNull(gql.ID)},
				"max_depth": &gql.ArgumentConfig{Type: gql.Int},
			},
			Resolve: func(p gql.ResolveParams) (interface{}, error) {
				rootID, _ := p.Args["root_id"].(string)
				maxDepth, _ := p.Args["max_depth"].(int)
				if maxDepth == 0 {
					maxDepth = 5
				}
				tenantID, _ := b.getTenantID(p)
				if tenantID == 0 {
					tenantID = 1
				}
				columns := b.columnList(graph.Entities["employee"])
				// Build qualified column lists
				baseCols := "e." + strings.Join(columns, ", e.")
				recurCols := "e." + strings.Join(columns, ", e.")
				outerCols := "emp_tree." + strings.Join(columns, ", emp_tree.")
				query := fmt.Sprintf(
					"WITH RECURSIVE emp_tree AS ("+
						" SELECT %s, 1 AS depth FROM hcm.employee e WHERE e.id = $1 AND e.tenant_id = $2"+
						" UNION ALL"+
						" SELECT %s, et.depth + 1 FROM hcm.employee e JOIN emp_tree et ON e.manager_id = et.id WHERE e.tenant_id = $2 AND et.depth < $3"+
						") SELECT %s FROM emp_tree WHERE emp_tree.id != $1 ORDER BY emp_tree.depth, emp_tree.id",
					baseCols, recurCols, outerCols)
				rows, err := b.pool.Query(context.Background(), query, rootID, tenantID, maxDepth)
				if err != nil {
					return nil, err
				}
				defer rows.Close()
				var results []map[string]interface{}
				for rows.Next() {
					vals := b.makeScanDest(len(columns))
					rows.Scan(vals...)
					results = append(results, b.buildResultMap(columns, vals))
				}
				return results, nil
			},
		}
	}

	

    // ============ CUSTOM CRM QUERIES ============

    // pipeline_summary (sum opportunity amounts by stage)
    queryFields["pipeline_summary"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "PipelineSummary",
            Fields: gql.Fields{
                "stage":        &gql.Field{Type: gql.String},
                "count":        &gql.Field{Type: gql.Int},
                "total_amount": &gql.Field{Type: gql.Float},
            },
        })),
        Args: gql.FieldConfigArgument{"assigned_to": &gql.ArgumentConfig{Type: gql.Int}},
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            userID, _ := p.Args["assigned_to"].(int)
            tenantID, _ := core.ExtractTenantID(p.Context)
            if tenantID == 0 { tenantID = 1 }
            query := "SELECT stage, count(*), COALESCE(SUM(amount),0) FROM crm.opportunity WHERE tenant_id = $1"
            args := []interface{}{tenantID}
            if userID > 0 { query += " AND assigned_to = $2"; args = append(args, userID) }
            query += " GROUP BY stage ORDER BY stage"
            rows, err := b.pool.Query(context.Background(), query, args...)
            if err != nil { return nil, err }
            defer rows.Close()
            var results []map[string]interface{}
            for rows.Next() {
                var s string; var c int; var t float64
                rows.Scan(&s, &c, &t)
                results = append(results, map[string]interface{}{"stage": s, "count": c, "total_amount": t})
            }
            return results, nil
        },
    }

    // activity_timeline (filterable activity log)
    queryFields["activity_timeline"] = &gql.Field{
        Type: gql.NewList(types["activity"]),
        Args: gql.FieldConfigArgument{
            "client_id":      &gql.ArgumentConfig{Type: gql.Int},
            "opportunity_id": &gql.ArgumentConfig{Type: gql.Int},
            "lead_id":        &gql.ArgumentConfig{Type: gql.Int},
            "limit":          &gql.ArgumentConfig{Type: gql.Int},
        },
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            tenantID, _ := core.ExtractTenantID(p.Context)
            if tenantID == 0 { tenantID = 1 }
            query := "SELECT id, tenant_id, lead_id, opportunity_id, customer_id, activity_type, subject, description, due_date, completed FROM crm.activity WHERE tenant_id = $1"
            args := []interface{}{tenantID}
            idx := 2
            if v, ok := p.Args["client_id"].(int); ok && v > 0 { query += fmt.Sprintf(" AND customer_id = $%d", idx); args = append(args, v); idx++ }
            if v, ok := p.Args["opportunity_id"].(int); ok && v > 0 { query += fmt.Sprintf(" AND opportunity_id = $%d", idx); args = append(args, v); idx++ }
            if v, ok := p.Args["lead_id"].(int); ok && v > 0 { query += fmt.Sprintf(" AND lead_id = $%d", idx); args = append(args, v); idx++ }
            query += " ORDER BY due_date DESC NULLS LAST"
            if v, ok := p.Args["limit"].(int); ok && v > 0 { query += fmt.Sprintf(" LIMIT %d", v) }
            rows, err := b.pool.Query(context.Background(), query, args...)
            if err != nil { return nil, err }
            defer rows.Close()
            var results []map[string]interface{}
            for rows.Next() {
                var id, tID, lID, oID, cID int
                var at, sub, desc string
                var dd interface{}
                var comp bool
                rows.Scan(&id, &tID, &lID, &oID, &cID, &at, &sub, &desc, &dd, &comp)
                results = append(results, map[string]interface{}{"id": id, "lead_id": lID, "opportunity_id": oID, "customer_id": cID, "activity_type": at, "subject": sub, "description": desc, "due_date": dd, "completed": comp})
            }
            return results, nil
        },
    }

    // forecast_summary (weighted pipeline)
    queryFields["forecast_summary"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "ForecastSummary",
            Fields: gql.Fields{
                "assigned_to":    &gql.Field{Type: gql.Int},
                "weighted_amount": &gql.Field{Type: gql.Float},
            },
        })),
        Args: gql.FieldConfigArgument{
            "period_start": &gql.ArgumentConfig{Type: gql.String},
            "period_end":   &gql.ArgumentConfig{Type: gql.String},
        },
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            s, _ := p.Args["period_start"].(string)
            e, _ := p.Args["period_end"].(string)
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            q := `SELECT COALESCE(assigned_to,0), COALESCE(SUM(amount * probability / 100.0),0) FROM crm.opportunity WHERE tenant_id = $1 AND stage NOT IN ('closed_won','closed_lost')`
            a := []interface{}{tid}
            i := 2
            if s != "" { q += fmt.Sprintf(" AND expected_close_date >= $%d", i); a = append(a, s); i++ }
            if e != "" { q += fmt.Sprintf(" AND expected_close_date <= $%d", i); a = append(a, e); i++ }
            q += " GROUP BY assigned_to ORDER BY assigned_to"
            rows, err := b.pool.Query(context.Background(), q, a...)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var u int; var w float64
                rows.Scan(&u, &w)
                res = append(res, map[string]interface{}{"assigned_to": u, "weighted_amount": w})
            }
            return res, nil
        },
    }

	
    // bom_explosion (recursive BOM component list)
    queryFields["bom_explosion"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "BomExplosion",
            Fields: gql.Fields{
                "product_id":   &gql.Field{Type: gql.Int},
                "component_id": &gql.Field{Type: gql.Int},
                "quantity":     &gql.Field{Type: gql.Float},
                "level":        &gql.Field{Type: gql.Int},
            },
        })),
        Args: gql.FieldConfigArgument{
            "product_id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.Int)},
            "quantity":   &gql.ArgumentConfig{Type: gql.Float},
        },
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            prodID, _ := p.Args["product_id"].(int)
            qty, _ := p.Args["quantity"].(float64)
            if qty == 0 { qty = 1 }
            tenantID, _ := core.ExtractTenantID(p.Context)
            if tenantID == 0 { tenantID = 1 }
            query := `WITH RECURSIVE bom_tree AS (
                SELECT bl.component_id, (bl.quantity * $2) AS qty, 1 AS level
                FROM inv.bom b JOIN inv.bom_line bl ON b.id = bl.bom_id
                WHERE b.product_id = $1 AND b.tenant_id = $3
                UNION ALL
                SELECT bl.component_id, (bl.quantity * bt.qty) AS qty, bt.level + 1
                FROM inv.bom b JOIN inv.bom_line bl ON b.id = bl.bom_id
                JOIN bom_tree bt ON b.product_id = bt.component_id
                WHERE b.tenant_id = $3 AND bt.level < 10
            )
            SELECT $1 AS product_id, component_id, qty, level FROM bom_tree ORDER BY level, component_id`
            rows, err := b.pool.Query(context.Background(), query, prodID, qty, tenantID)
            if err != nil { return nil, err }
            defer rows.Close()
            var results []map[string]interface{}
            for rows.Next() {
                var pid, cid, level int
                var quantity float64
                rows.Scan(&pid, &cid, &quantity, &level)
                results = append(results, map[string]interface{}{"product_id": pid, "component_id": cid, "quantity": quantity, "level": level})
            }
            return results, nil
        },
    }

	
    // mrp_summary (demand, supply, net requirements per product)
    queryFields["mrp_summary"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "MrpSummary",
            Fields: gql.Fields{
                "product_id":    &gql.Field{Type: gql.Int},
                "total_demand":   &gql.Field{Type: gql.Float},
                "total_supply":   &gql.Field{Type: gql.Float},
                "net_requirement": &gql.Field{Type: gql.Float},
            },
        })),
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            tenantID, _ := core.ExtractTenantID(p.Context)
            if tenantID == 0 { tenantID = 1 }
            query := `
                WITH demand AS (
                    SELECT product_id, SUM(quantity) as qty FROM inv.reservation GROUP BY product_id
                ),
                supply AS (
                    SELECT product_id, SUM(quantity) as qty FROM inv.stock_quant GROUP BY product_id
                )
                SELECT p.id, COALESCE(d.qty,0), COALESCE(s.qty,0), COALESCE(d.qty,0) - COALESCE(s.qty,0)
                FROM inv.product p LEFT JOIN demand d ON p.id = d.product_id LEFT JOIN supply s ON p.id = s.product_id
                WHERE p.tenant_id = $1`
            rows, err := b.pool.Query(context.Background(), query, tenantID)
            if err != nil { return nil, err }
            defer rows.Close()
            var results []map[string]interface{}
            for rows.Next() {
                var pid int
                var d, s, n float64
                rows.Scan(&pid, &d, &s, &n)
                results = append(results, map[string]interface{}{"product_id": pid, "total_demand": d, "total_supply": s, "net_requirement": n})
            }
            return results, nil
        },
    }

	
    // ar_aging (overdue invoices summary)
    queryFields["ar_aging"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "ArAging",
            Fields: gql.Fields{
                "days_overdue": &gql.Field{Type: gql.String},
                "count":        &gql.Field{Type: gql.Int},
                "total":        &gql.Field{Type: gql.Float},
            },
        })),
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            tenantID, _ := core.ExtractTenantID(p.Context)
            if tenantID == 0 { tenantID = 1 }
            q := `SELECT CASE WHEN CURRENT_DATE - due_date <= 0 THEN 'current' WHEN CURRENT_DATE - due_date <= 30 THEN '1-30' WHEN CURRENT_DATE - due_date <= 60 THEN '31-60' ELSE '60+' END AS bucket, count(*), COALESCE(SUM(total_amount),0) FROM finance.customer_invoice WHERE tenant_id = $1 AND status = 'posted' AND due_date IS NOT NULL GROUP BY bucket ORDER BY bucket`
            rows, err := b.pool.Query(context.Background(), q, tenantID)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var b string; var c int; var t float64
                rows.Scan(&b, &c, &t)
                res = append(res, map[string]interface{}{"days_overdue": b, "count": c, "total": t})
            }
            return res, nil
        },
    }

	
    // ap_aging (overdue payables summary)
    queryFields["ap_aging"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "ApAging",
            Fields: gql.Fields{
                "days_overdue": &gql.Field{Type: gql.String},
                "count":        &gql.Field{Type: gql.Int},
                "total":        &gql.Field{Type: gql.Float},
            },
        })),
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            tenantID, _ := core.ExtractTenantID(p.Context)
            if tenantID == 0 { tenantID = 1 }
            q := `SELECT CASE WHEN CURRENT_DATE - due_date <= 0 THEN 'current' WHEN CURRENT_DATE - due_date <= 30 THEN '1-30' WHEN CURRENT_DATE - due_date <= 60 THEN '31-60' ELSE '60+' END AS bucket, count(*), COALESCE(SUM(total_amount),0) FROM finance.vendor_invoice WHERE tenant_id = $1 AND status = 'posted' AND due_date IS NOT NULL GROUP BY bucket ORDER BY bucket`
            rows, err := b.pool.Query(context.Background(), q, tenantID)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var b string; var c int; var t float64
                rows.Scan(&b, &c, &t)
                res = append(res, map[string]interface{}{"days_overdue": b, "count": c, "total": t})
            }
            return res, nil
        },
    }

	
    // tenant_list (public)
    if _, ok := types["tenant"]; !ok {
        queryFields["tenants"] = &gql.Field{
            Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
                Name: "TenantInfo",
                Fields: gql.Fields{
                    "id":               &gql.Field{Type: gql.Int},
                    "name":             &gql.Field{Type: gql.String},
                    "data_region":      &gql.Field{Type: gql.String},
                    "hosting_provider": &gql.Field{Type: gql.String},
                },
            })),
            Resolve: func(p gql.ResolveParams) (interface{}, error) {
                rows, err := b.pool.Query(context.Background(),
                    "SELECT id, name, COALESCE(data_region,''), COALESCE(hosting_provider,'') FROM core._tenant")
                if err != nil { return nil, err }
                defer rows.Close()
                var res []map[string]interface{}
                for rows.Next() {
                    var id int; var name, region, provider string
                    rows.Scan(&id, &name, &region, &provider)
                    res = append(res, map[string]interface{}{
                        "id": id, "name": name,
                        "data_region": region, "hosting_provider": provider,
                    })
                }
                return res, nil
            },
        }
    }

	
    // stock_aging (inventory aging by days since last move)
    queryFields["stock_aging"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "StockAging",
            Fields: gql.Fields{
                "product_id": &gql.Field{Type: gql.Int},
                "location_id": &gql.Field{Type: gql.Int},
                "quantity": &gql.Field{Type: gql.Float},
                "days_in_stock": &gql.Field{Type: gql.Int},
            },
        })),
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            q := `SELECT sq.product_id, sq.location_id, sq.quantity, EXTRACT(DAY FROM CURRENT_DATE - COALESCE(sm.created_at, sq.updated_at))::int FROM inv.stock_quant sq LEFT JOIN LATERAL (SELECT created_at FROM inv.stock_move WHERE product_id = sq.product_id AND to_location_id = sq.location_id ORDER BY created_at DESC LIMIT 1) sm ON true WHERE sq.tenant_id = $1`
            rows, err := b.pool.Query(context.Background(), q, tid)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var pid, lid, days int
                var qty float64
                rows.Scan(&pid, &lid, &qty, &days)
                res = append(res, map[string]interface{}{"product_id": pid, "location_id": lid, "quantity": qty, "days_in_stock": days})
            }
            return res, nil
        },
    }

	
    // customer_statement (open invoices and payments for a customer)
    queryFields["customer_statement"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "CustomerStatement",
            Fields: gql.Fields{
                "transaction_type": &gql.Field{Type: gql.String},
                "date":            &gql.Field{Type: gql.String},
                "amount":          &gql.Field{Type: gql.Float},
                "reference":       &gql.Field{Type: gql.String},
            },
        })),
        Args: gql.FieldConfigArgument{
            "customer_id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.Int)},
        },
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            custID, _ := p.Args["customer_id"].(int)
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            q := `SELECT 'invoice' AS transaction_type, invoice_date::text AS date, total_amount, invoice_number AS reference FROM finance.customer_invoice WHERE tenant_id = $1 AND customer_id = $2 AND status = 'posted'
                  UNION ALL
                  SELECT 'payment' AS transaction_type, payment_date::text AS date, amount, reference FROM finance.customer_payment WHERE tenant_id = $1 AND customer_id = $2 ORDER BY 2`
            rows, err := b.pool.Query(context.Background(), q, tid, custID)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var ttype, d, ref string
                var amt float64
                rows.Scan(&ttype, &d, &amt, &ref)
                res = append(res, map[string]interface{}{"transaction_type": ttype, "date": d, "amount": amt, "reference": ref})
            }
            return res, nil
        },
    }

	
    // budget_vs_actual (per account, per period)
    queryFields["budget_vs_actual"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "BudgetVsActual",
            Fields: gql.Fields{
                "account_code": &gql.Field{Type: gql.String},
                "budget":       &gql.Field{Type: gql.Float},
                "actual":       &gql.Field{Type: gql.Float},
                "variance":     &gql.Field{Type: gql.Float},
            },
        })),
        Args: gql.FieldConfigArgument{
            "period_id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.Int)},
        },
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            periodID, _ := p.Args["period_id"].(int)
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            q := `SELECT a.code, COALESCE(SUM(bl.planned_amount),0), COALESCE(SUM(jl.debit - jl.credit),0), COALESCE(SUM(bl.planned_amount),0) - COALESCE(SUM(jl.debit - jl.credit),0)
                  FROM finance.account a
                  LEFT JOIN finance.budget_line bl ON bl.account_id = a.id
                  LEFT JOIN finance.budget b ON bl.budget_id = b.id AND b.fiscal_period_id = $1
                  LEFT JOIN finance.journal_line jl ON jl.account_id = a.id
                  LEFT JOIN finance.journal_entry je ON jl.journal_entry_id = je.id AND je.fiscal_period_id = $1 AND je.status = 'posted'
                  WHERE a.tenant_id = $2
                  GROUP BY a.code`
            rows, err := b.pool.Query(context.Background(), q, periodID, tid)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var code string
                var bud, act, vars float64
                rows.Scan(&code, &bud, &act, &vars)
                res = append(res, map[string]interface{}{"account_code": code, "budget": bud, "actual": act, "variance": vars})
            }
            return res, nil
        },
    }

	
    // atp_check (available-to-promise for a product)
    queryFields["atp_check"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "AtpResult",
            Fields: gql.Fields{
                "product_id":       &gql.Field{Type: gql.Int},
                "on_hand":          &gql.Field{Type: gql.Float},
                "planned_receipts": &gql.Field{Type: gql.Float},
                "demand":           &gql.Field{Type: gql.Float},
                "available":        &gql.Field{Type: gql.Float},
            },
        })),
        Args: gql.FieldConfigArgument{
            "product_id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.Int)},
        },
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            prodID, _ := p.Args["product_id"].(int)
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            var onHand, planned, demand float64
            b.pool.QueryRow(context.Background(), "SELECT COALESCE(SUM(quantity),0) FROM inv.stock_quant WHERE product_id = $1 AND tenant_id = $2", prodID, tid).Scan(&onHand)
            b.pool.QueryRow(context.Background(), "SELECT COALESCE(SUM(quantity),0) FROM inv.planned_order WHERE product_id = $1 AND order_type = 'purchase' AND status IN ('planned','approved') AND tenant_id = $2", prodID, tid).Scan(&planned)
            b.pool.QueryRow(context.Background(), "SELECT COALESCE(SUM(quantity),0) FROM crm.sales_order_line sol JOIN crm.sales_order so ON sol.sales_order_id = so.id WHERE sol.product_id = $1 AND so.status = 'confirmed' AND so.tenant_id = $2", prodID, tid).Scan(&demand)
            avail := onHand + planned - demand
            return []map[string]interface{}{{"product_id": prodID, "on_hand": onHand, "planned_receipts": planned, "demand": demand, "available": avail}}, nil
        },
    }

    // supply_demand_pegging (view pegging records)
    queryFields["supply_demand_pegging"] = &gql.Field{
        Type: gql.NewList(types["pegging"]),
        Args: gql.FieldConfigArgument{"product_id": &gql.ArgumentConfig{Type: gql.Int}},
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            prodID, _ := p.Args["product_id"].(int)
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            query := "SELECT id, tenant_id, supply_type, supply_id, demand_type, demand_id, quantity FROM scm.pegging WHERE tenant_id = $1"
            args := []interface{}{tid}
            if prodID > 0 { query += " AND (supply_type = 'stock' AND supply_id IN (SELECT id FROM inv.stock_quant WHERE product_id = $2)) OR (demand_type = 'sales_order' AND demand_id IN (SELECT id FROM crm.sales_order_line WHERE product_id = $2))"; args = append(args, prodID) }
            rows, err := b.pool.Query(context.Background(), query, args...)
            if err != nil { return nil, err }
            defer rows.Close()
            var results []map[string]interface{}
            for rows.Next() {
                var id, tid2, suppID, demID int
                var sType, dType string
                var qty float64
                rows.Scan(&id, &tid2, &sType, &suppID, &dType, &demID, &qty)
                results = append(results, map[string]interface{}{"id": id, "supply_type": sType, "supply_id": suppID, "demand_type": dType, "demand_id": demID, "quantity": qty})
            }
            return results, nil
        },
    }

    // sop_summary (aggregate S&OP per period)
    queryFields["sop_summary"] = &gql.Field{
        Type: gql.NewList(types["sop_plan"]),
        Args: gql.FieldConfigArgument{"period_start": &gql.ArgumentConfig{Type: gql.String}, "period_end": &gql.ArgumentConfig{Type: gql.String}},
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            s, _ := p.Args["period_start"].(string)
            e, _ := p.Args["period_end"].(string)
            query := "SELECT id, tenant_id, period_date, demand_forecast, supply_plan, financial_target, status FROM scm.sop_plan WHERE tenant_id = $1"
            args := []interface{}{tid}
            if s != "" { query += " AND period_date >= $2"; args = append(args, s) }
            if e != "" { query += " AND period_date <= $3"; args = append(args, e) }
            query += " ORDER BY period_date"
            rows, err := b.pool.Query(context.Background(), query, args...)
            if err != nil { return nil, err }
            defer rows.Close()
            var results []map[string]interface{}
            for rows.Next() {
                var id, tid2 int
                var pd, df, sp, ft, st string
                rows.Scan(&id, &tid2, &pd, &df, &sp, &ft, &st)
                results = append(results, map[string]interface{}{"id": id, "period_date": pd, "demand_forecast": df, "supply_plan": sp, "financial_target": ft, "status": st})
            }
            return results, nil
        },
    }

	
    // inventory_turns (annualized)
    queryFields["inventory_turns"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "InventoryTurn",
            Fields: gql.Fields{
                "product_id": &gql.Field{Type: gql.Int},
                "cogs":       &gql.Field{Type: gql.Float},
                "avg_stock":  &gql.Field{Type: gql.Float},
                "turns":      &gql.Field{Type: gql.Float},
            },
        })),
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            q := `SELECT sv.product_id, COALESCE(SUM(sv.total_value),0) AS cogs, COALESCE(AVG(sq.quantity),0) AS avg_stock,
                         CASE WHEN AVG(sq.quantity) > 0 THEN SUM(sv.total_value) / AVG(sq.quantity) ELSE 0 END AS turns
                  FROM inv.stock_valuation sv JOIN inv.stock_quant sq ON sv.product_id = sq.product_id
                  WHERE sv.tenant_id = $1 AND sv.date >= CURRENT_DATE - INTERVAL '12 months' AND sq.tenant_id = $1
                  GROUP BY sv.product_id ORDER BY turns DESC LIMIT 20`
            rows, err := b.pool.Query(context.Background(), q, tid)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var pid int; var cogs, stock, turns float64
                rows.Scan(&pid, &cogs, &stock, &turns)
                res = append(res, map[string]interface{}{"product_id": pid, "cogs": cogs, "avg_stock": stock, "turns": turns})
            }
            return res, nil
        },
    }

    // service_level (order fulfillment rate)
    queryFields["service_level"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "ServiceLevel",
            Fields: gql.Fields{
                "period":         &gql.Field{Type: gql.String},
                "orders_total":    &gql.Field{Type: gql.Int},
                "orders_shipped":  &gql.Field{Type: gql.Int},
                "fill_rate":       &gql.Field{Type: gql.Float},
            },
        })),
        Args: gql.FieldConfigArgument{"months": &gql.ArgumentConfig{Type: gql.Int}},
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            months, _ := p.Args["months"].(int)
            if months == 0 { months = 6 }
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            q := fmt.Sprintf(`SELECT to_char(date_trunc('month', so.order_date), 'YYYY-MM'), COUNT(*) AS total,
                            COUNT(CASE WHEN so.status = 'shipped' THEN 1 END) AS shipped,
                            CASE WHEN COUNT(*) > 0 THEN COUNT(CASE WHEN so.status = 'shipped' THEN 1 END)::float / COUNT(*)::float ELSE 0 END AS rate
                             FROM crm.sales_order so WHERE so.tenant_id = $1 AND so.order_date >= CURRENT_DATE - INTERVAL '%d months'
                             GROUP BY date_trunc('month', so.order_date) ORDER BY 1`, months)
            rows, err := b.pool.Query(context.Background(), q, tid)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var p string; var t, s int; var r float64
                rows.Scan(&p, &t, &s, &r)
                res = append(res, map[string]interface{}{"period": p, "orders_total": t, "orders_shipped": s, "fill_rate": r})
            }
            return res, nil
        },
    }

	
    // project_gantt (tasks with dates and dependencies for a project)
    queryFields["project_gantt"] = &gql.Field{
        Type: gql.NewList(types["task"]),
        Args: gql.FieldConfigArgument{"project_id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.Int)}},
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            projID, _ := p.Args["project_id"].(int)
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            rows, err := b.pool.Query(context.Background(), "SELECT id, tenant_id, project_id, name, start_date, end_date, predecessor_id, dependency_type, percent_complete, status FROM pm.task WHERE project_id = $1 AND tenant_id = $2 ORDER BY id", projID, tid)
            if err != nil { return nil, err }
            defer rows.Close()
            var results []map[string]interface{}
            for rows.Next() {
                var id, tid2, proj, predId int; var name, depType, status string; var sDate, eDate interface{}; var pct float64
                rows.Scan(&id, &tid2, &proj, &name, &sDate, &eDate, &predId, &depType, &pct, &status)
                results = append(results, map[string]interface{}{"id": id, "name": name, "start_date": sDate, "end_date": eDate, "predecessor_id": predId, "dependency_type": depType, "percent_complete": pct, "status": status})
            }
            return results, nil
        },
    }

    // project_profitability (revenue, cost, margin per project)
    queryFields["project_profitability"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "ProjectProfitability",
            Fields: gql.Fields{
                "project_id": &gql.Field{Type: gql.Int},
                "revenue":    &gql.Field{Type: gql.Float},
                "cost":       &gql.Field{Type: gql.Float},
                "margin":     &gql.Field{Type: gql.Float},
            },
        })),
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            q := `SELECT p.id, COALESCE(SUM(pr.earned_value),0), COALESCE(SUM(pc.amount),0), COALESCE(SUM(pr.earned_value),0) - COALESCE(SUM(pc.amount),0) FROM pm.project p LEFT JOIN pm.project_revenue pr ON p.id = pr.project_id LEFT JOIN pm.project_cost pc ON p.id = pc.project_id WHERE p.tenant_id = $1 GROUP BY p.id ORDER BY p.id`
            rows, err := b.pool.Query(context.Background(), q, tid)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var pid int; var rev, cost, margin float64
                rows.Scan(&pid, &rev, &cost, &margin)
                res = append(res, map[string]interface{}{"project_id": pid, "revenue": rev, "cost": cost, "margin": margin})
            }
            return res, nil
        },
    }

    // earned_value (SPI/CPI per project)
    queryFields["earned_value"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "EarnedValue",
            Fields: gql.Fields{
                "project_id": &gql.Field{Type: gql.Int},
                "spi":        &gql.Field{Type: gql.Float},
                "cpi":        &gql.Field{Type: gql.Float},
            },
        })),
        Args: gql.FieldConfigArgument{"project_id": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.Int)}},
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            projID, _ := p.Args["project_id"].(int)
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            var planned, earned, actual float64
            b.pool.QueryRow(context.Background(), "SELECT COALESCE(SUM(planned_cost),0), COALESCE(SUM(planned_cost * percent_complete / 100.0),0), COALESCE(SUM(actual_cost),0) FROM pm.task WHERE project_id = $1 AND tenant_id = $2", projID, tid).Scan(&planned, &earned, &actual)
            spi := 0.0; cpi := 0.0
            if planned > 0 { spi = earned / planned }
            if actual > 0 { cpi = earned / actual }
            return []map[string]interface{}{{"project_id": projID, "spi": spi, "cpi": cpi}}, nil
        },
    }

	
    // audit_trail (global event log)
    queryFields["audit_trail"] = &gql.Field{
        Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
            Name: "AuditEntry",
            Fields: gql.Fields{
                "event_id":  &gql.Field{Type: gql.Int},
                "entity":    &gql.Field{Type: gql.String},
                "entity_id": &gql.Field{Type: gql.Int},
                "action":    &gql.Field{Type: gql.String},
                "created_at": &gql.Field{Type: gql.String},
            },
        })),
        Args: gql.FieldConfigArgument{
            "entity":    &gql.ArgumentConfig{Type: gql.String},
            "entity_id": &gql.ArgumentConfig{Type: gql.Int},
            "limit":     &gql.ArgumentConfig{Type: gql.Int},
        },
        Resolve: func(p gql.ResolveParams) (interface{}, error) {
            tid, _ := core.ExtractTenantID(p.Context)
            if tid == 0 { tid = 1 }
            entity, _ := p.Args["entity"].(string)
            entityID, _ := p.Args["entity_id"].(int)
            limit, _ := p.Args["limit"].(int)
            if limit == 0 { limit = 50 }
            q := "SELECT event_id, entity, entity_id, action, created_at FROM core.audit_trail WHERE tenant_id = $1"
            args := []interface{}{tid}
            idx := 2
            if entity != "" { q += fmt.Sprintf(" AND entity = $%d", idx); args = append(args, entity); idx++ }
            if entityID > 0 { q += fmt.Sprintf(" AND entity_id = $%d", idx); args = append(args, entityID); idx++ }
            q += fmt.Sprintf(" ORDER BY created_at DESC LIMIT %d", limit)
            rows, err := b.pool.Query(context.Background(), q, args...)
            if err != nil { return nil, err }
            defer rows.Close()
            var res []map[string]interface{}
            for rows.Next() {
                var id, eid int
                var ent, act, ts string
                rows.Scan(&id, &ent, &eid, &act, &ts)
                res = append(res, map[string]interface{}{"event_id": id, "entity": ent, "entity_id": eid, "action": act, "created_at": ts})
            }
            return res, nil
        },
    }

	
resolver := &FinancialReportResolver{b: b}
queryFields["trial_balance"] = &gql.Field{
    Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
        Name: "TrialBalanceItem",
        Fields: gql.Fields{
            "account_code": &gql.Field{Type: gql.String},
            "account_name": &gql.Field{Type: gql.String},
            "debit": &gql.Field{Type: gql.Float},
            "credit": &gql.Field{Type: gql.Float},
            "balance": &gql.Field{Type: gql.Float},
        },
    })),
    Args: gql.FieldConfigArgument{
        "currency_code": &gql.ArgumentConfig{Type: gql.String},
        "period_start": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.String)},
        "period_end": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.String)},
    },
    Resolve: resolver.TrialBalance,
}
queryFields["profit_loss"] = &gql.Field{
    Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
        Name: "ProfitLossItem",
        Fields: gql.Fields{
            "account_code": &gql.Field{Type: gql.String},
            "account_name": &gql.Field{Type: gql.String},
            "balance": &gql.Field{Type: gql.Float},
        },
    })),
    Args: gql.FieldConfigArgument{
        "currency_code": &gql.ArgumentConfig{Type: gql.String},
        "period_start": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.String)},
        "period_end": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.String)},
    },
    Resolve: resolver.ProfitLoss,
}
queryFields["balance_sheet"] = &gql.Field{
    Type: gql.NewList(gql.NewObject(gql.ObjectConfig{
        Name: "BalanceSheetItem",
        Fields: gql.Fields{
            "account_code": &gql.Field{Type: gql.String},
            "account_name": &gql.Field{Type: gql.String},
            "account_type": &gql.Field{Type: gql.String},
            "balance": &gql.Field{Type: gql.Float},
        },
    })),
    Args: gql.FieldConfigArgument{
        "currency_code": &gql.ArgumentConfig{Type: gql.String},
        "as_of_date": &gql.ArgumentConfig{Type: gql.NewNonNull(gql.String)},
    },
    Resolve: resolver.BalanceSheet,
}

	rootQuery := gql.NewObject(gql.ObjectConfig{Name: "Query", Fields: queryFields})
	rootMutation := gql.NewObject(gql.ObjectConfig{Name: "Mutation", Fields: mutationFields})
	schemaConfig := gql.SchemaConfig{Query: rootQuery, Mutation: rootMutation}
	schema, err := gql.NewSchema(schemaConfig)
	if err != nil {
		return gql.Schema{}, err
	}
	b.cachedSchema = schema
	b.lastEpoch = graph.LoadedAt.Unix()
	return schema, nil
}

// ---------- Object / Input type builders ----------
func (b *Builder) buildObjectType(entity *core.Entity) *gql.Object { /* ... same as before ... */
	fields := gql.Fields{
		"id": &gql.Field{
			Type: gql.NewNonNull(gql.ID),
			Resolve: func(p gql.ResolveParams) (interface{}, error) {
				return p.Source.(map[string]interface{})["id"], nil
			},
		},
	}
	for _, field := range entity.Fields {
		ft := mapType(field.DataType)
		fieldName := field.Name
		fields[fieldName] = &gql.Field{
			Type: ft,
			Resolve: func(p gql.ResolveParams) (interface{}, error) {
				return p.Source.(map[string]interface{})[fieldName], nil
			},
		}
	}
	return gql.NewObject(gql.ObjectConfig{Name: entity.Name, Fields: fields})
}

func (b *Builder) buildInputType(entity *core.Entity) *gql.InputObject {
	if len(entity.Fields) == 0 { return nil }
	inputFields := gql.InputObjectConfigFieldMap{}
	for _, field := range entity.Fields {
		ft := mapType(field.DataType)
		inputFields[field.Name] = &gql.InputObjectFieldConfig{Type: ft}
	}
	return gql.NewInputObject(gql.InputObjectConfig{Name: entity.Name + "_input", Fields: inputFields})
}

func getUserFromContext(ctx context.Context) *core.User {
	u, _ := ctx.Value("user").(*core.User)
	return u
}

func (b *Builder) whereClause(entity *core.Entity, tenantID int, user *core.User, action string) (string, []interface{}) {
	var conditions []string
	var args []interface{}
	if entity.IsTenantScoped && tenantID > 0 {
		conditions = append(conditions, fmt.Sprintf("tenant_id = $1"))
		args = append(args, tenantID)
	}
	if user != nil && b.enforcer != nil {
		filters, _ := b.enforcer.GetRowFilters(context.Background(), user, action, entity.Name)
		for _, f := range filters {
			conditions = append(conditions, f)
		}
	}
	if len(conditions) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func (b *Builder) runBeforeSaveHooks(ctx context.Context, entity *core.Entity, record map[string]interface{}, tenantID int, user *core.User) ([]string, error) {
	if b.hookClient == nil { return nil, nil }
	hookName := "validate_" + entity.Name
	contextData := map[string]interface{}{"tenant_id": tenantID}
	if user != nil {
		contextData["user_id"] = user.ID
	}
	errors, err := b.hookClient.CallBeforeSaveHook(ctx, hookName, entity.Name, record, contextData)
	if err != nil {
		log.Printf("hook %s call failed: %v", hookName, err)
		return []string{"Internal hook error"}, err
	}
	return errors, nil
}

func (b *Builder) makeGetResolver(entity *core.Entity) gql.FieldResolveFn {
	return func(p gql.ResolveParams) (interface{}, error) {
		id, _ := p.Args["id"].(string)
		columns := b.columnList(entity)
		query := "SELECT " + strings.Join(columns, ", ") + " FROM " + entity.TableName
		user := getUserFromContext(p.Context)
		tenantID, _ := b.getTenantID(p)
		where, args := b.whereClause(entity, tenantID, user, "read")
		query += where
		if where == "" {
			query += " WHERE id = $1"
			args = append(args, id)
		} else {
			query += fmt.Sprintf(" AND id = $%d", len(args)+1)
			args = append(args, id)
		}
		row := b.pool.QueryRow(context.Background(), query, args...)
		return b.scanOne(row, columns)
	}
}

func (b *Builder) makeListResolver(entity *core.Entity) gql.FieldResolveFn {
	return func(p gql.ResolveParams) (interface{}, error) {
		columns := b.columnList(entity)
		query := "SELECT " + strings.Join(columns, ", ") + " FROM " + entity.TableName
		user := getUserFromContext(p.Context)
		tenantID, _ := b.getTenantID(p)
		where, args := b.whereClause(entity, tenantID, user, "read")
		query += where
		if ob, ok := p.Args["order_by"].(string); ok && ob != "" {
			col := strings.Split(ob, " ")[0]
			if b.isSafeColumn(entity, col) {
				query += " ORDER BY " + ob
			}
		}
		if limit, ok := p.Args["limit"].(int); ok && limit > 0 {
			query += fmt.Sprintf(" LIMIT %d", limit)
		}
		if offset, ok := p.Args["offset"].(int); ok && offset > 0 {
			query += fmt.Sprintf(" OFFSET %d", offset)
		}
		rows, err := b.pool.Query(context.Background(), query, args...)
		if err != nil { return nil, err }
		defer rows.Close()
		var results []map[string]interface{}
		for rows.Next() {
			vals := b.makeScanDest(len(columns))
			if err := rows.Scan(vals...); err != nil { return nil, err }
			results = append(results, b.buildResultMap(columns, vals))
		}
		return results, nil
	}
}

func (b *Builder) makeCreateResolver(entity *core.Entity) gql.FieldResolveFn {
	return func(p gql.ResolveParams) (interface{}, error) {
		input, _ := p.Args["input"].(map[string]interface{})
		tenantID, _ := b.getTenantID(p)
		user := getUserFromContext(p.Context)
		errors, err := b.runBeforeSaveHooks(context.Background(), entity, input, tenantID, user)
		if err != nil { return nil, err }
		if len(errors) > 0 { return nil, fmt.Errorf("validation failed: %s", strings.Join(errors, "; ")) }
		tx, err := b.pool.Begin(context.Background())
		if err != nil { return nil, err }
		defer tx.Rollback(context.Background())
		columns, placeholders, args := b.buildInsertArgs(entity, input, tenantID)
		query := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) RETURNING id", entity.TableName, strings.Join(columns, ", "), strings.Join(placeholders, ", "))
		var newID string
		if err := tx.QueryRow(context.Background(), query, args...).Scan(&newID); err != nil { return nil, err }
		if b.publisher != nil {
			b.publisher.Record(context.Background(), tx, tenantID, entity.Name, newID, entity.Name+".created", map[string]interface{}{"id": newID})
		}
		if err := tx.Commit(context.Background()); err != nil { return nil, err }
		return b.makeGetResolver(entity)(gql.ResolveParams{Args: map[string]interface{}{"id": newID}, Context: p.Context})
	}
}

func (b *Builder) makeUpdateResolver(entity *core.Entity) gql.FieldResolveFn {
	return func(p gql.ResolveParams) (interface{}, error) {
		id, _ := p.Args["id"].(string)
		input, _ := p.Args["input"].(map[string]interface{})
		input["id"] = id
		tenantID, _ := b.getTenantID(p)
		user := getUserFromContext(p.Context)
		errors, err := b.runBeforeSaveHooks(context.Background(), entity, input, tenantID, user)
		if err != nil { return nil, err }
		if len(errors) > 0 { return nil, fmt.Errorf("validation failed: %s", strings.Join(errors, "; ")) }
		tx, err := b.pool.Begin(context.Background())
		if err != nil { return nil, err }
		defer tx.Rollback(context.Background())
		setClauses, args := b.buildUpdateArgs(entity, input, tenantID)
		query := fmt.Sprintf("UPDATE %s SET %s WHERE id = $%d", entity.TableName, strings.Join(setClauses, ", "), len(args)+1)
		args = append(args, id)
		if entity.IsTenantScoped && tenantID > 0 {
			query += fmt.Sprintf(" AND tenant_id = %d", tenantID)
		}
		if _, err := tx.Exec(context.Background(), query, args...); err != nil { return nil, err }
		if b.publisher != nil {
			b.publisher.Record(context.Background(), tx, tenantID, entity.Name, id, entity.Name+".updated", map[string]interface{}{"id": id})
		}
		if err := tx.Commit(context.Background()); err != nil { return nil, err }
		return b.makeGetResolver(entity)(gql.ResolveParams{Args: map[string]interface{}{"id": id}, Context: p.Context})
	}
}

func (b *Builder) makeDeleteResolver(entity *core.Entity) gql.FieldResolveFn {
	return func(p gql.ResolveParams) (interface{}, error) {
		id, _ := p.Args["id"].(string)
		tenantID, _ := b.getTenantID(p)
		query := fmt.Sprintf("DELETE FROM %s WHERE id = $1", entity.TableName)
		if entity.IsTenantScoped && tenantID > 0 {
			query += fmt.Sprintf(" AND tenant_id = %d", tenantID)
		}
		if _, err := b.pool.Exec(context.Background(), query, id); err != nil { return nil, err }
		return id, nil
	}
}

func (b *Builder) buildInsertArgs(entity *core.Entity, input map[string]interface{}, tenantID int) ([]string, []string, []interface{}) {
	columns, placeholders := []string{}, []string{}
	args := []interface{}{}
	i := 1
	if entity.IsTenantScoped && tenantID > 0 {
		columns = append(columns, "tenant_id")
		placeholders = append(placeholders, fmt.Sprintf("$%d", i))
		args = append(args, tenantID)
		i++
	}
	for _, field := range entity.Fields {
		if val, ok := input[field.Name]; ok {
			val = convertValue(field.DataType, val)
			columns = append(columns, field.Name)
			placeholders = append(placeholders, fmt.Sprintf("$%d", i))
			args = append(args, val)
			i++
		}
	}
	return columns, placeholders, args
}

func (b *Builder) buildUpdateArgs(entity *core.Entity, input map[string]interface{}, tenantID int) ([]string, []interface{}) {
	setClauses := []string{}
	args := []interface{}{}
	i := 1
	for _, field := range entity.Fields {
		if val, ok := input[field.Name]; ok {
			val = convertValue(field.DataType, val)
			setClauses = append(setClauses, fmt.Sprintf("%s = $%d", field.Name, i))
			args = append(args, val)
			i++
		}
	}
	return setClauses, args
}

func (b *Builder) getTenantID(p gql.ResolveParams) (int, error) {
	if p.Context == nil { return 0, fmt.Errorf("context not found") }
	tid, ok := p.Context.Value(core.TenantKey).(int)
	if !ok { return 0, fmt.Errorf("tenant_id not found in context") }
	return tid, nil
}

func (b *Builder) columnList(entity *core.Entity) []string {
	cols := []string{"id"}
	for _, f := range entity.Fields { cols = append(cols, f.Name) }
	return cols
}
func (b *Builder) scanOne(row pgx.Row, columns []string) (map[string]interface{}, error) {
	vals := b.makeScanDest(len(columns))
	if err := row.Scan(vals...); err != nil { return nil, err }
	return b.buildResultMap(columns, vals), nil
}
func (b *Builder) makeScanDest(n int) []interface{} {
	dests := make([]interface{}, n)
	for i := 0; i < n; i++ { var v interface{}; dests[i] = &v }
	return dests
}
func (b *Builder) buildResultMap(columns []string, vals []interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	for i, col := range columns {
		v := *(vals[i].(*interface{}))
		result[col] = normalizeValue(v)
	}
	return result
}
func (b *Builder) isSafeColumn(entity *core.Entity, col string) bool {
	if col == "id" { return true }
	for _, f := range entity.Fields { if f.Name == col { return true } }
	return false
}

func convertValue(dataType string, val interface{}) interface{} {
	if dataType == "integer" || dataType == "serial" {
		switch v := val.(type) { case float64: return int(v); case string: return v }
	}
	if dataType == "numeric" {
		switch v := val.(type) { case float64: return v; case int: return float64(v); case string: return v }
	}
	return val
}


func normalizeValue(v interface{}) interface{} {
    if v == nil {
        return nil
    }
    switch val := v.(type) {
    case pgtype.Numeric:
        f, _ := val.Float64Value()
        return f.Float64
    case pgtype.Date:
        return val.Time.Format("2006-01-02")
    case pgtype.Timestamptz:
        return val.Time.Format("2006-01-02T15:04:05Z")
    case []byte:
        return string(val)
    default:
        return v
    }
}

func mapType(dbType string) gql.Type {
	switch dbType {
	case "text", "date": return gql.String
	case "boolean": return gql.Boolean
	case "integer", "serial": return gql.Int
	case "numeric": return gql.Float
	default: return gql.String
	}
}
