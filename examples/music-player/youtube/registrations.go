package youtube

import (
	"context"

	"github.com/asaidimu/go-anansi/v8/core/document"

	"github.com/asaidimu/hestia/core/abstract"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
)

const (
	messageCreate = "youtube:import:job:create"
	messageGet    = "youtube:import:job:get"
	messageList   = "youtube:import:job:list"
	messageCancel = "youtube:import:job:cancel"
)

// Registrations returns the message surface of the YouTube importer.
//
// The frontend reaches these through the Hestia client dispatch
// (`HestiaClient.dispatch`) rather than a generated Wails service binding, so
// routes, permissions and transport handling are derived from the message
// names like every other feature.
func Registrations(svc *Service) []abstract.MessageRegistration {
	return []abstract.MessageRegistration{
		{
			Name:        messageCreate,
			Description: "Import a YouTube playlist or video as an album",
			Intent:      abstract.Create,
			Enabled:     true,
			Input: abstract.Input{
				Schema: importCreateInputSchema(),
			},
			Output: jobOutputSchema(),
			Handler: dispatch.Handle[ImportCreateInput](func(_ context.Context, _ abstract.Message, input *ImportCreateInput) (*abstract.Result, error) {
				job, err := svc.StartImport(input.URL)
				if err != nil {
					return nil, err
				}
				return jobResult(job)
			}),
		},
		{
			Name:        messageGet,
			Description: "Get the status of a YouTube import job",
			Intent:      abstract.Read,
			Enabled:     true,
			Input: abstract.Input{
				Schema:          importJobInputSchema(),
				ResourceIDField: "job_id",
			},
			Output: jobOutputSchema(),
			Handler: dispatch.Handle[ImportJobInput](func(_ context.Context, _ abstract.Message, input *ImportJobInput) (*abstract.Result, error) {
				job, err := svc.GetJob(input.JobID)
				if err != nil {
					return nil, err
				}
				return jobResult(job)
			}),
		},
		{
			Name:        messageList,
			Description: "List recent YouTube import jobs",
			Intent:      abstract.Read,
			Enabled:     true,
			Input: abstract.Input{
				Schema: importListInputSchema(),
			},
			Output: jobListOutputSchema(),
			Handler: dispatch.Handle[ImportListInput](func(_ context.Context, _ abstract.Message, _ *ImportListInput) (*abstract.Result, error) {
				jobs := svc.ListJobs()
				docs := make([]*document.Document, 0, len(jobs))
				for _, job := range jobs {
					doc, err := newJobDocument(job)
					if err != nil {
						return nil, err
					}
					docs = append(docs, doc)
				}
				return dispatch.NewDocumentsResult(docs), nil
			}),
		},
		{
			Name:        messageCancel,
			Description: "Cancel a running YouTube import job",
			Intent:      abstract.Update,
			Enabled:     true,
			Input: abstract.Input{
				Schema:          importJobInputSchema(),
				ResourceIDField: "job_id",
			},
			Output: jobOutputSchema(),
			Handler: dispatch.Handle[ImportJobInput](func(_ context.Context, _ abstract.Message, input *ImportJobInput) (*abstract.Result, error) {
				job, err := svc.Cancel(input.JobID)
				if err != nil {
					return nil, err
				}
				return jobResult(job)
			}),
		},
	}
}
