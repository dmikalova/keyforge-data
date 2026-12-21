package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/api/option"
	runapi "google.golang.org/api/run/v2"
)

// TestReviser checks that a new index rolls one revision per interval, and
// that the patch keeps the other annotations of the template.
func TestReviser(t *testing.T) {
	ann := map[string]string{"mklv.tech/config-version": "2"}
	var patches []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(runapi.GoogleCloudRunV2Service{
				Template: &runapi.GoogleCloudRunV2RevisionTemplate{Annotations: ann},
			})
		case http.MethodPatch:
			body, _ := io.ReadAll(r.Body)
			patches = append(patches, r.URL.Query().Get("updateMask")+" "+string(body))
			var svc runapi.GoogleCloudRunV2Service
			_ = json.Unmarshal(body, &svc)
			ann = svc.Template.Annotations
			_, _ = io.WriteString(w, `{}`)
		}
	}))
	defer srv.Close()

	runs, err := runapi.NewService(context.Background(),
		option.WithEndpoint(srv.URL), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	r := &reviser{runs: runs, service: "projects/p/locations/l/services/s", every: time.Hour}
	log := slog.New(slog.DiscardHandler)
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	ctx := context.Background()

	r.after(ctx, log, "v1", now)
	r.after(ctx, log, "v2", now.Add(time.Minute))
	if len(patches) != 1 || !strings.HasPrefix(patches[0], "template.annotations ") ||
		ann[indexAnnotation] != "v1" || ann["mklv.tech/config-version"] != "2" {
		t.Fatalf("first roll: %q %v", patches, ann)
	}

	r.after(ctx, log, "v2", now.Add(2*time.Hour))
	if len(patches) != 2 || ann[indexAnnotation] != "v2" {
		t.Errorf("second roll: %q %v", patches, ann)
	}

	r.after(ctx, log, "v2", now.Add(4*time.Hour))
	if len(patches) != 2 {
		t.Errorf("the same version rolled again: %q", patches)
	}

	var none *reviser
	none.after(ctx, log, "v3", now)
}
