package pdfgenerator

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/go-pdf/fpdf"

	"golang/internal/task"
)

//go:embed assets/DejaVuSans.ttf
var dejaVuSans []byte

type Generator struct {
	store     *task.Store
	directory string
}

func New(store *task.Store, directory string) *Generator {
	return &Generator{store: store, directory: directory}
}

func (generator *Generator) Generate(context context.Context, taskID int64) error {
	foundTask, err := generator.store.GetByID(context, taskID)
	if err != nil {
		return err
	}

	filename := "task-" + strconv.FormatInt(foundTask.ID, 10) + ".pdf"
	pdfURL := "/uploads/" + filename
	if err := generator.writePDF(foundTask, filename); err != nil {
		return err
	}
	if _, err := generator.store.SavePDF(context, foundTask.ID, pdfURL); err != nil {
		if errors.Is(err, task.ErrNotFound) {
			_ = os.Remove(filepath.Join(generator.directory, filename))
		}
		return err
	}
	return nil
}

func (generator *Generator) writePDF(foundTask *task.Task, filename string) (returnError error) {
	if err := os.MkdirAll(generator.directory, 0o755); err != nil {
		return fmt.Errorf("create PDF directory: %w", err)
	}
	temporaryFile, err := os.CreateTemp(generator.directory, ".task-*.pdf")
	if err != nil {
		return fmt.Errorf("create temporary PDF: %w", err)
	}
	temporaryPath := temporaryFile.Name()
	defer func() {
		_ = temporaryFile.Close()
		if returnError != nil {
			_ = os.Remove(temporaryPath)
		}
	}()

	document := fpdf.New("P", "mm", "A4", "")
	document.SetMargins(20, 20, 20)
	document.SetTitle(fmt.Sprintf("Task #%d", foundTask.ID), true)
	document.AddUTF8FontFromBytes("dejavu", "", dejaVuSans)
	document.AddPage()
	document.SetTextColor(0, 0, 0)
	document.SetFont("dejavu", "", 16)
	document.MultiCell(0, 10, foundTask.Title, "", "L", false)
	document.Ln(4)

	writeField(document, "ID", strconv.FormatInt(foundTask.ID, 10))
	writeField(document, "User ID", strconv.FormatInt(foundTask.UserID, 10))
	writeField(document, "Title", foundTask.Title)
	writeField(document, "Done", strconv.FormatBool(foundTask.Done))
	writeField(document, "Created at", foundTask.CreatedAt.Format(time.RFC3339))
	writeField(document, "Description", foundTask.Description)
	writeField(document, "Image URL", stringValue(foundTask.ImageUrl))
	writeField(document, "Priority", string(foundTask.Priority))
	writeField(document, "Assigned agent ID", int64Value(foundTask.AssignedAgentID))
	assignedAt := "—"
	if foundTask.AssignedAt.Valid {
		assignedAt = foundTask.AssignedAt.Time.Format(time.RFC3339)
	}
	writeField(document, "Assigned at", assignedAt)

	if err := document.OutputAndClose(temporaryFile); err != nil {
		return fmt.Errorf("write PDF: %w", err)
	}
	if err := os.Rename(temporaryPath, filepath.Join(generator.directory, filename)); err != nil {
		return fmt.Errorf("publish PDF: %w", err)
	}
	return nil
}

func writeField(document *fpdf.Fpdf, label, value string) {
	document.SetFont("dejavu", "", 10)
	document.CellFormat(0, 6, label, "", 1, "L", false, 0, "")
	if value == "" {
		value = "—"
	}
	document.SetFont("dejavu", "", 11)
	document.MultiCell(0, 6, value, "", "L", false)
	document.Ln(2)
}

func stringValue(value *string) string {
	if value == nil {
		return "—"
	}
	return *value
}

func int64Value(value *int64) string {
	if value == nil {
		return "—"
	}
	return strconv.FormatInt(*value, 10)
}
