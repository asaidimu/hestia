package youtube

import (
	"encoding/json"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/document"
	"github.com/asaidimu/go-anansi/v8/core/schema/definition"

	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
)

func TestMessageSchemasAreValid(t *testing.T) {
	inputs := map[string]*definition.Schema{
		messageCreate: importCreateInputSchema(),
		messageGet:    importJobInputSchema(),
		messageList:   importListInputSchema(),
		messageCancel: importJobInputSchema(),
	}
	for name, schema := range inputs {
		if issues, ok := dispatch.ValidateInputSchema(schema); !ok {
			t.Fatalf("%s: invalid input schema: %v", name, issues)
		}
	}

	// Output schemas are built during module registration; building them here
	// catches a malformed DTO before boot.
	_ = jobOutputSchema()
	_ = jobListOutputSchema()
}

func TestCreateInputBindsPayload(t *testing.T) {
	pool, err := document.NewDocumentPool(importCreateInputSchema())
	if err != nil {
		t.Fatalf("NewDocumentPool: %v", err)
	}
	doc, err := pool.New()
	if err != nil {
		t.Fatalf("pool.New: %v", err)
	}
	if err := json.Unmarshal([]byte(`{"payload":{"url":"https://www.youtube.com/watch?v=abc"}}`), doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	var input ImportCreateInput
	if err := doc.BindToTag(&input, "input"); err != nil {
		t.Fatalf("BindToTag: %v", err)
	}
	if input.URL != "https://www.youtube.com/watch?v=abc" {
		t.Fatalf("URL = %q", input.URL)
	}
}

func TestJobInputBindsArguments(t *testing.T) {
	pool, err := document.NewDocumentPool(importJobInputSchema())
	if err != nil {
		t.Fatalf("NewDocumentPool: %v", err)
	}
	doc, err := pool.New()
	if err != nil {
		t.Fatalf("pool.New: %v", err)
	}
	if err := json.Unmarshal([]byte(`{"arguments":{"job_id":"job-1"}}`), doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	var input ImportJobInput
	if err := doc.BindToTag(&input, "input"); err != nil {
		t.Fatalf("BindToTag: %v", err)
	}
	if input.JobID != "job-1" {
		t.Fatalf("JobID = %q", input.JobID)
	}
}

// TestJobDocumentShape pins the wire shape the frontend polls: the job fields
// live at the document root and `id` is the stable address used for get/cancel.
func TestJobDocumentShape(t *testing.T) {
	job := &Job{
		ID:       "job-1",
		URL:      "https://www.youtube.com/watch?v=abc",
		Status:   "downloading",
		Progress: 42.5,
		Message:  "Downloading 1/2",
		Created:  1234,
	}

	doc, err := newJobDocument(job)
	if err != nil {
		t.Fatalf("newJobDocument: %v", err)
	}
	if id, _ := doc.GetString("_id_"); id == "" {
		t.Fatal("_id_ should be generated")
	}
	if id, _ := doc.GetString("id"); id != job.ID {
		t.Fatalf("id = %q, want %q", id, job.ID)
	}
	if url, _ := doc.GetString("url"); url != job.URL {
		t.Fatalf("url = %q, want %q", url, job.URL)
	}
	if status, _ := doc.GetString("status"); status != job.Status {
		t.Fatalf("status = %q, want %q", status, job.Status)
	}
}
