package remoteconfig

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/example/app-runner/internal/mockcp"
)

func TestEveryConfigurationFetchAdvertisesTheProviderProxyJobNetwork(t *testing.T) {
	server := startMockControlPlane(t)
	stateDir, _ := enrolledStateDir(t, server)
	fetcher, err := NewFetcher(stateDir, server.WSURL())
	if err != nil {
		t.Fatal(err)
	}
	server.SetConfigurationResponses(mockcp.ConfigurationResponse{Status: http.StatusOK, Body: []byte(`{}`)})
	if _, err := fetcher.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := fetcher.FetchIfChanged(context.Background(), strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	requests := server.ConfigurationRequests()
	if len(requests) != 2 {
		t.Fatalf("requests = %+v", requests)
	}
	for _, request := range requests {
		if !slices.Contains(strings.Split(request.Features, ","), "job_network_provider_proxy") {
			t.Fatalf("features header = %q", request.Features)
		}
	}
}
