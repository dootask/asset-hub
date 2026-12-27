package repo

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/dootask/asset-hub/internal/model"
)

type CreateConsumableInventoryTaskPayload struct {
	Name        string
	Scope       string
	Filters     map[string]any
	Owner       string
	Status      string
	Description string
}

type UpdateConsumableInventoryEntryInput struct {
	ID                string
	HasActualQuantity bool
	ActualQuantity    *int
	HasActualReserved bool
	ActualReserved    *int
	HasNote           bool
	Note              *string
}

type UpdateConsumableInventoryTaskPayload struct {
	Status  string
	Entries []UpdateConsumableInventoryEntryInput
}

func (s *Store) ListConsumableInventoryTasks() ([]model.ConsumableInventoryTaskSummary, error) {
	rows, err := s.DB.Query(
		`SELECT t.id, t.name, t.scope, t.filters, t.owner, t.status, t.description, t.created_at, t.updated_at,
		        COUNT(e.id) AS total_entries,
		        SUM(CASE WHEN e.status = 'recorded' THEN 1 ELSE 0 END) AS recorded_entries,
		        SUM(CASE WHEN IFNULL(e.variance_quantity, 0) != 0 OR IFNULL(e.variance_reserved, 0) != 0 THEN 1 ELSE 0 END) AS variance_entries
		 FROM consumable_inventory_tasks t
		 LEFT JOIN consumable_inventory_entries e ON e.task_id = t.id
		 GROUP BY t.id
		 ORDER BY datetime(t.created_at) DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []model.ConsumableInventoryTaskSummary{}
	for rows.Next() {
		var item model.ConsumableInventoryTaskSummary
		var scope, filters, owner, desc sql.NullString
		var tot, rec, vari sql.NullInt64
		if err := rows.Scan(
			&item.ID, &item.Name, &scope, &filters, &owner, &item.Status, &desc, &item.CreatedAt, &item.UpdatedAt,
			&tot, &rec, &vari,
		); err != nil {
			return nil, err
		}
		item.Scope = nullStrPtr(scope)
		item.Filters = parseJSONMap(filters)
		item.Owner = nullStrPtr(owner)
		item.Description = nullStrPtr(desc)
		item.Stats = model.ConsumableInventoryStats{
			TotalEntries:    int(tot.Int64),
			RecordedEntries: int(rec.Int64),
			VarianceEntries: int(vari.Int64),
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetConsumableInventoryTask(id string) (*model.ConsumableInventoryTaskDetail, error) {
	var t model.ConsumableInventoryTask
	var scope, filters, owner, desc sql.NullString
	err := s.DB.QueryRow(
		`SELECT id, name, scope, filters, owner, status, description, created_at, updated_at
		 FROM consumable_inventory_tasks WHERE id = ? LIMIT 1`,
		id,
	).Scan(&t.ID, &t.Name, &scope, &filters, &owner, &t.Status, &desc, &t.CreatedAt, &t.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.Scope = nullStrPtr(scope)
	t.Filters = parseJSONMap(filters)
	t.Owner = nullStrPtr(owner)
	t.Description = nullStrPtr(desc)

	rows, err := s.DB.Query(
		`SELECT id, task_id, consumable_id, consumable_name, category, keeper,
		        expected_quantity, expected_reserved, actual_quantity, actual_reserved,
		        variance_quantity, variance_reserved, note, status, created_at, updated_at
		 FROM consumable_inventory_entries WHERE task_id = ? ORDER BY consumable_name`,
		id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []model.ConsumableInventoryEntry{}
	stats := model.ConsumableInventoryStats{}
	for rows.Next() {
		var e model.ConsumableInventoryEntry
		var cat, keeper, note sql.NullString
		var actQ, actR, varQ, varR sql.NullInt64
		if err := rows.Scan(
			&e.ID, &e.TaskID, &e.ConsumableID, &e.ConsumableName, &cat, &keeper,
			&e.ExpectedQuantity, &e.ExpectedReserved, &actQ, &actR, &varQ, &varR,
			&note, &e.Status, &e.CreatedAt, &e.UpdatedAt,
		); err != nil {
			return nil, err
		}
		e.Category = nullStrPtr(cat)
		e.Keeper = nullStrPtr(keeper)
		e.ActualQuantity = nullIntPtr(actQ)
		e.ActualReserved = nullIntPtr(actR)
		e.VarianceQuantity = nullIntPtr(varQ)
		e.VarianceReserved = nullIntPtr(varR)
		e.Note = nullStrPtr(note)
		entries = append(entries, e)

		if e.Status == "recorded" {
			stats.RecordedEntries++
		}
		vq := 0
		if e.VarianceQuantity != nil {
			vq = *e.VarianceQuantity
		}
		vr := 0
		if e.VarianceReserved != nil {
			vr = *e.VarianceReserved
		}
		if vq != 0 || vr != 0 {
			stats.VarianceEntries++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	stats.TotalEntries = len(entries)
	return &model.ConsumableInventoryTaskDetail{
		ConsumableInventoryTask: t,
		Entries:                 entries,
		Stats:                   stats,
	}, nil
}

func (s *Store) CreateConsumableInventoryTask(payload CreateConsumableInventoryTaskPayload) (*model.ConsumableInventoryTaskDetail, error) {
	where := []string{"deleted_at IS NULL"}
	args := []any{}
	if payload.Filters != nil {
		if rawCats, ok := payload.Filters["categories"].([]any); ok {
			var cats []string
			for _, rc := range rawCats {
				if str, ok := rc.(string); ok && strings.TrimSpace(str) != "" {
					cats = append(cats, strings.TrimSpace(str))
				}
			}
			if len(cats) > 0 {
				ph := make([]string, len(cats))
				for i, c := range cats {
					ph[i] = "?"
					args = append(args, c)
				}
				where = append(where, "category IN ("+strings.Join(ph, ", ")+")")
			}
		} else if cats, ok := payload.Filters["categories"].([]string); ok && len(cats) > 0 {
			ph := make([]string, len(cats))
			for i, c := range cats {
				ph[i] = "?"
				args = append(args, c)
			}
			where = append(where, "category IN ("+strings.Join(ph, ", ")+")")
		}
		if keeper, ok := payload.Filters["keeper"].(string); ok && strings.TrimSpace(keeper) != "" {
			where = append(where, "keeper = ?")
			args = append(args, strings.TrimSpace(keeper))
		}
	}

	type snapRow struct {
		id, name string
		cat, kpr sql.NullString
		qty, res int
	}
	rows, err := s.DB.Query(
		`SELECT id, name, category, keeper, quantity, reserved_quantity FROM consumables WHERE `+strings.Join(where, " AND ")+` ORDER BY name`,
		args...,
	)
	if err != nil {
		return nil, err
	}
	var items []snapRow
	for rows.Next() {
		var r snapRow
		if err := rows.Scan(&r.id, &r.name, &r.cat, &r.kpr, &r.qty, &r.res); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, r)
	}
	rows.Close()
	if len(items) == 0 {
		return nil, errors.New("匹配范围内没有可盘点的耗材，无法创建任务。")
	}

	id := "CINV-" + strings.ToUpper(shortUUID(6))
	status := payload.Status
	if status == "" {
		status = "draft"
	}
	var scopeVal, ownerVal, descVal any
	if payload.Scope != "" {
		scopeVal = payload.Scope
	}
	if payload.Owner != "" {
		ownerVal = payload.Owner
	}
	if payload.Description != "" {
		descVal = payload.Description
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(
		`INSERT INTO consumable_inventory_tasks (id, name, scope, filters, owner, status, description, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, datetime('now'), datetime('now'))`,
		id, payload.Name, scopeVal, marshalJSONNullable(payload.Filters), ownerVal, status, descVal,
	); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	stmt, err := tx.Prepare(
		`INSERT INTO consumable_inventory_entries (
		   id, task_id, consumable_id, consumable_name, category, keeper, expected_quantity, expected_reserved, status, created_at, updated_at
		 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'pending', datetime('now'), datetime('now'))`,
	)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	defer stmt.Close()
	for _, it := range items {
		eid := "CINE-" + strings.ToUpper(shortUUID(8))
		var catVal, kprVal any
		if it.cat.Valid {
			catVal = it.cat.String
		}
		if it.kpr.Valid {
			kprVal = it.kpr.String
		}
		if _, err := stmt.Exec(eid, id, it.id, it.name, catVal, kprVal, it.qty, it.res); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetConsumableInventoryTask(id)
}

func (s *Store) UpdateConsumableInventoryTask(id string, payload UpdateConsumableInventoryTaskPayload) (*model.ConsumableInventoryTaskDetail, error) {
	existing, err := s.GetConsumableInventoryTask(id)
	if err != nil || existing == nil {
		return nil, err
	}
	shouldRefresh := len(payload.Entries) > 0 && payload.Status != "completed"

	tx, err := s.DB.Begin()
	if err != nil {
		return nil, err
	}
	for _, entry := range payload.Entries {
		var taskID, curStatus string
		var expQ, expR int
		err := tx.QueryRow(`SELECT task_id, expected_quantity, expected_reserved, status FROM consumable_inventory_entries WHERE id = ? LIMIT 1`, entry.ID).
			Scan(&taskID, &expQ, &expR, &curStatus)
		if err == sql.ErrNoRows {
			_ = tx.Rollback()
			return nil, errors.New("盘点记录不存在")
		}
		if err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		if taskID != id {
			_ = tx.Rollback()
			return nil, errors.New("记录不属于当前盘点任务")
		}
		var actQ, actR, varQ, varR, noteVal any
		if entry.ActualQuantity != nil {
			actQ = *entry.ActualQuantity
			varQ = *entry.ActualQuantity - expQ
		}
		if entry.ActualReserved != nil {
			actR = *entry.ActualReserved
			varR = *entry.ActualReserved - expR
		}
		if entry.Note != nil && strings.TrimSpace(*entry.Note) != "" {
			noteVal = strings.TrimSpace(*entry.Note)
		}
		nextStatus := "recorded"
		if entry.ActualQuantity == nil && entry.ActualReserved == nil && (!entry.HasNote || entry.Note == nil) {
			nextStatus = curStatus
		}
		if _, err := tx.Exec(
			`UPDATE consumable_inventory_entries
			 SET actual_quantity = ?, actual_reserved = ?, variance_quantity = ?, variance_reserved = ?,
			     note = ?, status = ?, updated_at = datetime('now')
			 WHERE id = ?`,
			actQ, actR, varQ, varR, noteVal, nextStatus, entry.ID,
		); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}
	if payload.Status != "" && payload.Status != existing.Status {
		if _, err := tx.Exec(`UPDATE consumable_inventory_tasks SET status = ?, updated_at = datetime('now') WHERE id = ?`, payload.Status, id); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	if shouldRefresh {
		var pending int
		if err := s.DB.QueryRow(`SELECT COUNT(1) FROM consumable_inventory_entries WHERE task_id = ? AND status = 'pending'`, id).Scan(&pending); err == nil && pending == 0 {
			_, _ = s.DB.Exec(`UPDATE consumable_inventory_tasks SET status = 'completed', updated_at = datetime('now') WHERE id = ?`, id)
		}
	}
	return s.GetConsumableInventoryTask(id)
}
