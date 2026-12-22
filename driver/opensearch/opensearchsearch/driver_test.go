package opensearchsearch_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/opensearch-project/opensearch-go/v5"
	"github.com/opensearch-project/opensearch-go/v5/opensearchapi"

	"arkoren.dev/core/service/search"
	"arkoren.dev/core/service/search/searchtest"
	"arkoren.dev/driver/opensearch/opensearchsearch"
)

// testAddress is the OpenSearch node of this module's compose.yaml. The
// environment variable OPENSEARCH_URL overrides it.
const testAddress = "http://127.0.0.1:19200"

// newTestDriver returns a started driver for the compose service that stops
// with the test. Node discovery is off because the node publishes its
// container address, which the host cannot reach.
func newTestDriver(t *testing.T, layers ...opensearchsearch.Options) *opensearchsearch.Driver {
	t.Helper()

	address := testAddress

	if env := os.Getenv("OPENSEARCH_URL"); env != "" {
		address = env
	}

	layers = append(layers, opensearchsearch.Options{
		Client: func(config *opensearchapi.Config) {
			config.Client.DiscoverNodesOnStart = new(false)
			config.Client.DiscoverNodesInterval = -1
			config.Client.NodeStatsInterval = -1
		},
	})

	driver, err := opensearchsearch.New(address, layers...)

	if err != nil {
		t.Fatalf("New: %v", err)
	}

	t.Cleanup(func() {
		if err := driver.Stop(t.Context()); err != nil {
			t.Errorf("Stop: %v", err)
		}
	})

	if err := driver.Start(t.Context()); err != nil {
		t.Fatalf("Start (run docker compose up -d --wait in driver/opensearch): %v", err)
	}

	return driver
}

// TestConformance runs the search conformance suite against a real OpenSearch
// node.
func TestConformance(t *testing.T) {
	if testing.Short() {
		t.Skip("needs the OpenSearch service of compose.yaml")
	}

	searchtest.Run(t, func(t *testing.T) search.Driver {
		return newTestDriver(t, {
			IndexPrefix: "arkoren_test_",
		})
	})
}

// constructionTransport observes every native request, regardless of endpoint.
// It never claims network success or contacts a real service: unexpected probes
// are rejected at the application's supported native RoundTripper boundary.
type constructionTransport struct {
	// requests counts attempted seed-health, discovery, and periodic requests.
	requests atomic.Int64
}

// RoundTrip records the attempt and rejects it without fabricating a healthy
// node or an HTTP response. All requests are relevant to the no-I/O assertion.
func (constructionTransport *constructionTransport) RoundTrip(*http.Request) (*http.Response, error) {
	constructionTransport.requests.Add(1)

	return nil, errors.New("isolated construction fixture rejects network activity")
}

// TestNewMakesNoNativeRequests verifies the real public constructor cannot
// attempt immediate or delayed native I/O before Start. A minute of virtual time
// covers the pinned SDK's default discovery and statistics polling intervals.
func TestNewMakesNoNativeRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := &constructionTransport{}
		hookCalls := 0
		driver, err := opensearchsearch.New("http://constructor.invalid:9200", {
			Client: func(config *opensearchapi.Config) {
				hookCalls++
				config.Client.Transport = transport
			},
		})

		if err != nil {
			t.Fatal(err)
		}

		if hookCalls != 1 {
			t.Fatalf("native hook calls=%d; want once during New", hookCalls)
		}

		if driver.Client() != nil {
			t.Fatal("New constructed a native client before Start")
		}

		time.Sleep(time.Minute) // Virtual time; no real network or wall-clock sleep.

		if err := driver.Stop(context.Background()); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		if got := transport.requests.Load(); got != 0 {
			t.Fatalf("New attempted %d native requests before Start; want zero", got)
		}
	})
}

// TestNewWithMultipleNodesMakesNoNativeRequests covers the SDK's distinct
// multi-node pool and health-refresh path. Ten virtual minutes exceed its
// five-minute maximum refresh interval; Stop must retire every bubble worker.
func TestNewWithMultipleNodesMakesNoNativeRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := &constructionTransport{}
		driver, err := opensearchsearch.New("http://constructor.invalid:9200", {
			Nodes: {
				"http://second-constructor.invalid:9200",
			},
			Client: func(config *opensearchapi.Config) {
				config.Client.Transport = transport
			},
		})

		if err != nil {
			t.Fatal(err)
		}

		time.Sleep(10 * time.Minute) // Virtual time; no wall-clock wait or network.

		if err := driver.Stop(context.Background()); err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		if got := transport.requests.Load(); got != 0 {
			t.Fatalf("multi-node New attempted %d native requests before Start; want zero", got)
		}
	})
}

// TestStartValidatesNativeURLs verifies the deferred native validation boundary:
// the hook runs at New, while Start preserves the SDK's URL error identity.
func TestStartValidatesNativeURLs(t *testing.T) {
	t.Parallel()

	hookCalls := 0
	driver, err := opensearchsearch.New("http://[malformed", {
		Client: func(*opensearchapi.Config) {
			hookCalls++
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if hookCalls != 1 || driver.Client() != nil {
		t.Fatalf("New returned client=%v after %d hook calls; want nil and one", driver.Client(), hookCalls)
	}

	if err := driver.Start(t.Context()); !errors.Is(err, opensearch.ErrCreateClient) {
		t.Fatalf("Start error=%v; want native ErrCreateClient", err)
	}

	if hookCalls != 1 || driver.Client() != nil {
		t.Fatal("failed native creation published a client or replayed the hook")
	}

	if err := driver.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// TestStartValidatesNativeCertificates checks SDK validation beyond URL parsing.
// New remains network-free and Start preserves the native certificate error.
func TestStartValidatesNativeCertificates(t *testing.T) {
	t.Parallel()

	driver, err := opensearchsearch.New("https://constructor.invalid:9200", {
		Client: func(config *opensearchapi.Config) {
			config.Client.CACert = []byte("not a PEM certificate")
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := driver.Start(t.Context()); !errors.Is(err, opensearch.ErrCreateTransport) {
		t.Fatalf("Start error=%v; want native ErrCreateTransport", err)
	}

	if driver.Client() != nil {
		t.Fatal("Start published a client despite an invalid native certificate")
	}

	if err := driver.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// ExampleNew demonstrates that the native hook runs during configuration, but
// native acquisition waits for Start. Stopping an unstarted driver needs no
// service and leaves the native accessor empty.
func ExampleNew() {
	hookCalls := 0
	driver, err := opensearchsearch.New("http://localhost:9200", {
		IndexPrefix: "shop_",
		Client: func(config *opensearchapi.Config) {
			hookCalls++
			config.Client.DisableRetry = true
		},
	})

	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println("native hook calls:", hookCalls)
	fmt.Println("native client before Start:", driver.Client())

	if err := driver.Stop(context.Background()); err != nil {
		fmt.Println(err)
	}

	// Output:
	// native hook calls: 1
	// native client before Start: <nil>
}

// TestIndexPrefixIsApplied verifies that Sync creates the prefixed index.
func TestIndexPrefixIsApplied(t *testing.T) {
	t.Parallel()

	engine, index, driver := integrationEngine(t)

	if err := engine.Sync(t.Context()); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	request, err := http.NewRequestWithContext(t.Context(), http.MethodHead, "/arkoren_extra_"+index.Name(), nil)

	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}

	response, err := driver.Client().Client.Request(request)

	if err != nil {
		t.Fatalf("Request: %v", err)
	}

	if response.StatusCode != http.StatusOK {
		t.Fatalf("prefixed index status = %d, want 200", response.StatusCode)
	}
}

// TestOptionsLayersAndNativeHookOrder checks that later layers replace the
// fields they set, the node input is copied, and the native hook runs once
// after all base settings.
func TestOptionsLayersAndNativeHookOrder(t *testing.T) {
	t.Parallel()

	nodes := []string{"http://os2:9200"}
	var addresses []string
	hookCalls := 0
	driver, err := opensearchsearch.New("http://os1:9200", {
		Nodes:    nodes,
		Username: "reader",
		Password: "password",
		Client: func(config *opensearchapi.Config) {
			hookCalls++
			addresses = slices.Clone(config.Client.Addresses)

			if config.Client.Username != "reader" || config.Client.Password != "password" {
				t.Fatal("native hook ran before base settings")
			}
		},
	}, {
		IndexPrefix: "shop_",
	})

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := driver.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})

	nodes[0] = "http://changed:9200"

	if hookCalls != 1 {
		t.Fatalf("hook calls=%d", hookCalls)
	}

	if !slices.Equal(addresses, []string{"http://os1:9200", "http://os2:9200"}) {
		t.Fatalf("native addresses = %v", addresses)
	}
}

// TestNewFromOnlyAppliesPrefix checks native hooks are not executed for a
// borrowed client and that the merged prefix reaches requests.
func TestNewFromOnlyAppliesPrefix(t *testing.T) {
	t.Parallel()

	paths := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodDelete {
			paths <- request.URL.Path
		}

		writer.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	client, err := opensearchapi.NewClient(opensearchapi.Config{
		Client: opensearch.Config{
			Addresses:            []string{server.URL},
			DiscoverNodesOnStart: new(false),
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})

	driver, err := opensearchsearch.NewFrom(client, {
		IndexPrefix: "shop_",
		Nodes:       []string{"not a URL"},
		Username:    "ignored",
		Password:    "ignored",
		Client: func(*opensearchapi.Config) {
			t.Fatal("NewFrom executed native construction hook")
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := driver.Drop(t.Context(), search.Schema{
		Name: "products",
	}); err != nil {
		t.Fatal(err)
	}

	path := <-paths

	if path != "/shop_products" || driver.Client() != client {
		t.Fatalf("path=%q", path)
	}

	if err := driver.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// TestNewRejectsAddressBeforeNativeHook verifies an invalid address is reported
// with no native client hook invocation.
func TestNewRejectsAddressBeforeNativeHook(t *testing.T) {
	t.Parallel()

	_, err := opensearchsearch.New("", {
		Client: func(*opensearchapi.Config) {
			t.Fatal("native hook ran despite invalid address")
		},
	})

	if err == nil {
		t.Fatal("empty address was accepted")
	}
}

// TestEmptyOptionsKeepDefaults verifies omitted and empty literals create fresh
// default settings without invoking native hooks or doing I/O.
func TestEmptyOptionsKeepDefaults(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]opensearchsearch.Options{
		nil,
		{
			{},
		},
	} {
		driver, err := opensearchsearch.New("http://localhost:9200", layers...)

		if err != nil {
			t.Fatal(err)
		}

		if err := driver.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

// TestOptionsNeverPrintThePassword checks the redaction of every way an
// Options value is formatted.
func TestOptionsNeverPrintThePassword(t *testing.T) {
	t.Parallel()

	settings := opensearchsearch.Options{
		IndexPrefix: "p_",
		Password:    "s3cret",
	}

	for _, text := range []string{
		fmt.Sprint(settings),
		fmt.Sprintf("%+v", settings),
		fmt.Sprintf("%#v", settings),
		settings.LogValue().String(),
	} {
		if strings.Contains(text, "s3cret") || !strings.Contains(text, "[REDACTED]") || !strings.Contains(text, "p_") {
			t.Errorf("formatted options = %q, want the password redacted and the prefix shown", text)
		}
	}
}

// TestNewRequiresAddress verifies that an empty address is rejected.
func TestNewRequiresAddress(t *testing.T) {
	t.Parallel()

	if _, err := opensearchsearch.New(""); err == nil {
		t.Fatal("New with an empty address succeeded")
	}
}

// TestIndexPrefixValidation verifies that prefixes outside [a-z0-9_] or longer
// than 64 bytes fail in both constructors with ErrInvalidName.
func TestIndexPrefixValidation(t *testing.T) {
	t.Parallel()

	client, err := opensearchapi.NewClient(opensearchapi.Config{})

	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})

	for _, prefix := range []string{"Shop_", "shop-", "shop.", "shöp", strings.Repeat("a", 65)} {
		_, err := opensearchsearch.New("http://localhost:9200", {
			IndexPrefix: prefix,
		})

		if !errors.Is(err, search.ErrInvalidName) {
			t.Errorf("New with prefix %q error = %v, want ErrInvalidName", prefix, err)
		}

		_, err = opensearchsearch.NewFrom(client, {
			IndexPrefix: prefix,
		})

		if !errors.Is(err, search.ErrInvalidName) {
			t.Errorf("NewFrom with prefix %q error = %v, want ErrInvalidName", prefix, err)
		}
	}
}

// TestNewFromDoesNotOwnTheClient verifies that Client returns the wrapped
// client and Stop leaves it open.
func TestNewFromDoesNotOwnTheClient(t *testing.T) {
	t.Parallel()

	client, err := opensearchapi.NewClient(opensearchapi.Config{})

	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})

	driver, err := opensearchsearch.NewFrom(client, {
		IndexPrefix: "shop_",
	})

	if err != nil {
		t.Fatalf("NewFrom: %v", err)
	}

	if driver.Client() != client {
		t.Fatal("Client is not the wrapped client")
	}

	if err := driver.Stop(t.Context()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

// TestUnderscoreIndexNeedsAPrefix verifies, without a server, that a name
// starting with an underscore fails before any request when there is no prefix.
func TestUnderscoreIndexNeedsAPrefix(t *testing.T) {
	t.Parallel()

	driver, err := opensearchsearch.New("http://127.0.0.1:1")

	if err != nil {
		t.Fatalf("New: %v", err)
	}

	t.Cleanup(func() {
		_ = driver.Stop(t.Context())
	})

	err = driver.Drop(t.Context(), search.Schema{
		Name: "_hidden",
	})

	if !errors.Is(err, search.ErrInvalidName) {
		t.Fatalf("Drop error = %v, want ErrInvalidName", err)
	}
}

// TestNewDisablesStartupDiscovery checks the hook's completed base settings:
// discovery stays opt-in when Start eventually constructs the native client.
func TestNewDisablesStartupDiscovery(t *testing.T) {
	t.Parallel()

	driver, err := opensearchsearch.New("http://127.0.0.1:1", {
		Client: func(config *opensearchapi.Config) {
			if config.Client.DiscoverNodesOnStart == nil || *config.Client.DiscoverNodesOnStart {
				t.Fatal("native defaults enable on-start discovery")
			}
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := driver.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
}
