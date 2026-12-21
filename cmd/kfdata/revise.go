package main

import (
	"context"
	"log/slog"
	"maps"
	"os"
	"time"

	"google.golang.org/api/option"
	runapi "google.golang.org/api/run/v2"

	"github.com/dmikalova/keyforge-data/deckstore"
)

// indexAnnotation is the template annotation of the service that names the
// index that its revision booted on. The infrastructure module ignores it.
const indexAnnotation = "mklv.tech/index-version"

// reviser rolls a new revision of a Cloud Run service after a new index, so
// that the service boots on it. Cloud Run keeps the old revision serving
// until the new one is ready. It rolls at most once per every.
type reviser struct {
	runs    *runapi.Service
	service string
	every   time.Duration
	last    time.Time
}

// newReviser makes the reviser of service, such as
// projects/p/locations/us-west1/services/keyforge-decks. It uses the key in
// KFDATA_GCP_CREDENTIALS, or the default credentials.
func newReviser(ctx context.Context, service string, every time.Duration) (*reviser, error) {
	var opts []option.ClientOption
	if key := os.Getenv(deckstore.CredentialsEnv); key != "" {
		opts = append(opts, option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(key)))
	}
	runs, err := runapi.NewService(ctx, opts...)
	if err != nil {
		return nil, err
	}
	return &reviser{runs: runs, service: service, every: every}, nil
}

// after rolls a revision for the index version, unless the last roll is
// newer than every or the service already names that version. A failure is
// logged: the service keeps its revision and the next index tries again.
func (r *reviser) after(ctx context.Context, log *slog.Logger, version string, now time.Time) {
	if r == nil || (!r.last.IsZero() && now.Sub(r.last) < r.every) {
		return
	}
	svc, err := r.runs.Projects.Locations.Services.Get(r.service).Context(ctx).Do()
	if err != nil {
		log.Error("read the service to roll", "service", r.service, "err", err)
		return
	}
	if svc.Template == nil {
		log.Error("the service has no template", "service", r.service)
		return
	}
	if svc.Template.Annotations[indexAnnotation] == version {
		r.last = now
		return
	}
	ann := maps.Clone(svc.Template.Annotations)
	if ann == nil {
		ann = map[string]string{}
	}
	ann[indexAnnotation] = version
	patch := &runapi.GoogleCloudRunV2Service{
		Template: &runapi.GoogleCloudRunV2RevisionTemplate{Annotations: ann},
	}
	if _, err := r.runs.Projects.Locations.Services.Patch(r.service, patch).
		UpdateMask("template.annotations").Context(ctx).Do(); err != nil {
		log.Error("roll a new revision", "service", r.service, "err", err)
		return
	}
	r.last = now
	log.Info("new revision rolled", "service", r.service, "index", version)
}
