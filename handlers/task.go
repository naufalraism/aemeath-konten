package handlers

import (
	"errors"

	"gorm.io/gorm"

	"github.com/naufalraism/aemeath"
	"github.com/naufalraism/aemeath/db"

	"github.com/naufalraism/aemeath-konten/models"
)

// ListTaskIn pages through the list: ?limit= (1 to 100, default 50)
// and ?offset= (how many items to skip).
type ListTaskIn struct {
	Limit  int `query:"limit" validate:"gte=0,lte=100"`
	Offset int `query:"offset" validate:"gte=0"`
}

// pageSize is the limit when the request gives none.
func (in ListTaskIn) pageSize() int {
	if in.Limit == 0 {
		return 50
	}
	return in.Limit
}

// CreateTaskIn is the request body of POST /api/tasks.
type CreateTaskIn struct {
	Name string `json:"name" validate:"required,min=1,max=100"`
}

// TaskByIDIn selects one Task through the {id} path parameter.
type TaskByIDIn struct {
	ID uint `path:"id"`
}

// UpdateTaskIn is the request of PUT /api/tasks/{id}.
type UpdateTaskIn struct {
	ID   uint   `path:"id"`
	Name string `json:"name" validate:"required,min=1,max=100"`
}

// TaskHandler registers the CRUD routes for Task under /api/tasks.
//
// It needs the database plugin to be registered first (sqlite.Open, postgres.Open or mysql.Open, then app.RegisterPlugin)
// and creates its own table when it is registered.
func TaskHandler(app *aemeath.App) {
	database, ok := aemeath.Lookup[*gorm.DB](app)
	if !ok {
		panic("handlers.TaskHandler: register the database plugin before the handlers (sqlite.Open and app.RegisterPlugin)")
	}
	if err := database.AutoMigrate(&models.Task{}); err != nil {
		panic("handlers.TaskHandler: migrating the Task table: " + err.Error())
	}
	group := app.Group("/api/tasks")

	// GET /api/tasks
	aemeath.GET(group, "/", func(c *aemeath.Ctx, in ListTaskIn) ([]models.Task, error) {
		items := []models.Task{}
		if err := db.From(c).Order("id").Limit(in.pageSize()).Offset(in.Offset).Find(&items).Error; err != nil {
			return nil, err
		}
		return items, nil
	}, aemeath.Summary("List Task items"), aemeath.Tags("Task"))

	// POST /api/tasks
	aemeath.POST(group, "/", func(c *aemeath.Ctx, in CreateTaskIn) (models.Task, error) {
		item := models.Task{Name: in.Name}
		if err := db.From(c).Create(&item).Error; err != nil {
			return models.Task{}, err
		}
		return item, nil
	}, aemeath.Summary("Create a Task"), aemeath.Tags("Task"), aemeath.Status(201))

	// GET /api/tasks/{id}
	aemeath.GET(group, "/{id}", func(c *aemeath.Ctx, in TaskByIDIn) (models.Task, error) {
		var item models.Task
		if err := db.From(c).First(&item, in.ID).Error; err != nil {
			return item, notFoundOrTask(err)
		}
		return item, nil
	}, aemeath.Summary("Get a Task"), aemeath.Tags("Task"))

	// PUT /api/tasks/{id}
	aemeath.PUT(group, "/{id}", func(c *aemeath.Ctx, in UpdateTaskIn) (models.Task, error) {
		var item models.Task
		if err := db.From(c).First(&item, in.ID).Error; err != nil {
			return item, notFoundOrTask(err)
		}
		item.Name = in.Name
		if err := db.From(c).Save(&item).Error; err != nil {
			return item, err
		}
		return item, nil
	}, aemeath.Summary("Update a Task"), aemeath.Tags("Task"))

	// DELETE /api/tasks/{id}
	aemeath.DELETE(group, "/{id}", func(c *aemeath.Ctx, in TaskByIDIn) (struct{}, error) {
		result := db.From(c).Delete(&models.Task{}, in.ID)
		if result.Error != nil {
			return struct{}{}, result.Error
		}
		if result.RowsAffected == 0 {
			return struct{}{}, aemeath.NotFound("Task not found")
		}
		return struct{}{}, nil
	}, aemeath.Summary("Delete a Task"), aemeath.Tags("Task"), aemeath.Status(204))
}

// notFoundOrTask turns "no such row" into a 404 and leaves any other error alone
// (it becomes a generic 500 that is only logged, never shown to the client).
func notFoundOrTask(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return aemeath.NotFound("Task not found")
	}
	return err
}
