package repository

import (
	"strings"

	"yingce/backend/internal/model"
)

func (r *Repository) RecentEcommerceRecognitionTasks(userID string, limit int) ([]model.Task, error) {
	if limit <= 0 {
		return nil, nil
	}
	scanLimit := limit * 4
	if scanLimit < 80 {
		scanLimit = 80
	}
	var candidates []model.Task
	err := r.db.Select("input_json", "result_json").
		Where("user_id = ? AND type = ? AND status = ?", userID, "canvas_text", model.TaskStatusSucceeded).
		Order("created_at desc, id desc").
		Limit(scanLimit).
		Find(&candidates).Error
	if err != nil {
		return nil, err
	}
	tasks := make([]model.Task, 0, limit)
	for _, task := range candidates {
		if strings.Contains(task.InputJSON, `"stage":"package-recognition"`) {
			tasks = append(tasks, task)
			if len(tasks) >= limit {
				break
			}
		}
	}
	return tasks, nil
}

func (r *Repository) RecentEcommerceDesignProjects(userID string, limit int) ([]model.EcommerceProject, error) {
	var projects []model.EcommerceProject
	err := r.db.Select("id", "draft_json", "plan_json").Where("user_id = ? AND plan_json <> ?", userID, "").Order("created_at desc, id desc").Limit(limit).Find(&projects).Error
	return projects, err
}
