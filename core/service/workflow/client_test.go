package workflow_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/service/workflow"
	"arkoren.dev/core/service/workflow/memoryworkflow"
	"arkoren.dev/core/service/workflow/workflowtest"
)

// TestClientConstructionSharesCodec verifies codec calls are deferred until
// Start and that the supplied codec, not a copy, serves the client.
func TestClientConstructionSharesCodec(t *testing.T) {
	t.Parallel()

	codec := &countingCodec{}
	client := workflow.NewClient(workflowtest.New(), {
		Codec: codec,
	})

	if codec.calls != 0 {
		t.Fatal("construction invoked codec")
	}

	w := workflow.New("codec-owner", noopWorkflow, {
		MaxDuration: time.Minute,
	})

	if _, err := client.Start(t.Context(), w, "run-1", "input"); err != nil {
		t.Fatal(err)
	}

	if codec.calls != 1 {
		t.Fatalf("shared codec calls=%d", codec.calls)
	}
}

// TestClientConstructionLaterNilCodecKeepsEarlier proves a later literal that
// leaves Codec nil does not replace an earlier codec, and that an empty client
// literal selects JSON.
func TestClientConstructionLaterNilCodecKeepsEarlier(t *testing.T) {
	t.Parallel()

	codec := &countingCodec{}
	client := workflow.NewClient(workflowtest.New(), {
		Codec: codec,
	}, {})

	w := workflow.New("codec-kept", noopWorkflow, {
		MaxDuration: time.Minute,
	})

	if _, err := client.Start(t.Context(), w, "run-1", "input"); err != nil {
		t.Fatal(err)
	}

	if codec.calls != 1 {
		t.Fatalf("earlier codec calls=%d", codec.calls)
	}

	driver := workflowtest.New()

	if _, err := workflow.NewClient(driver).Start(t.Context(), w, "run-2", "input"); err != nil {
		t.Fatal(err)
	}

	if got := string(driver.Started()[0].Input); got != `{"v":"input"}` {
		t.Fatalf("default codec input = %s", got)
	}
}

// TestClientConstructionPublishesToBus proves a later literal supplies the
// shared bus and that Start publishes through it.
func TestClientConstructionPublishesToBus(t *testing.T) {
	t.Parallel()

	bus := event.New()
	got := collect(t, bus, workflow.RunStarted)
	client := workflow.NewClient(workflowtest.New(), {
		Events: nil,
	}, {
		Events: bus,
	})

	w := workflow.New("constructed", noopWorkflow, {
		MaxDuration: time.Minute,
	})

	if _, err := client.Start(t.Context(), w, "run-1", "input"); err != nil {
		t.Fatal(err)
	}

	if len(*got) != 1 {
		t.Fatalf("events=%v", *got)
	}
}

// TestClientRejectsInvalidDeclarationBeforeDispatch keeps a sticky policy error
// meaningful even when the worker has a valid definition under the same name.
func TestClientRejectsInvalidDeclarationBeforeDispatch(t *testing.T) {
	t.Parallel()

	body := func(_ *workflow.Context, input string) (string, error) {
		return input, nil
	}

	valid := workflow.New("registered", body, {
		MaxDuration: time.Minute,
	})

	invalid := workflow.New("registered", body, {
		MaxDuration: -time.Second,
	})

	registry, err := workflow.Handlers(valid)

	if err != nil {
		t.Fatal(err)
	}

	driver := memoryworkflow.New(registry)
	t.Cleanup(func() {
		if err := driver.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})

	if _, err := workflow.NewClient(driver).Start(t.Context(), invalid, "run", "input"); !errors.Is(err, workflow.ErrInvalidOptions) {
		t.Fatalf("invalid declaration reached dispatch: %v", err)
	}
}

// TestClient checks typed facade submission, start options, result decoding,
// signaling, driver access, and failed submission on one fake call history.
func TestClient(t *testing.T) {
	w := workflow.New("client-wf", noopWorkflow, {
		MaxDuration: time.Minute,
	})

	sig := workflow.NewSignal[string]("note")
	driver := workflowtest.New()
	client := workflow.NewClient(driver)

	run, err := client.Start(t.Context(), w, "id-1", "in",
		{
			Delay: time.Second,
		}, {
			Metadata: map[string]string{"k": "v"},
		})

	if err != nil || run.ID() != "id-1" {
		t.Fatalf("Start = %v, %v", run, err)
	}

	call := driver.Started()[0]

	if call.Spec.Delay != time.Second || call.Spec.Metadata["k"] != "v" || string(call.Input) != `{"v":"in"}` {
		t.Fatalf("driver got options=%+v input=%s", call.Spec, call.Input)
	}

	driver.Complete("client-wf", "id-1", "done")

	if got, err := run.Result(t.Context()); err != nil || got != "done" {
		t.Fatalf("Result = %q, %v", got, err)
	}

	if _, err := client.Start(t.Context(), w, "id-3", "in"); err != nil {
		t.Fatal(err)
	}

	if err := client.Signal(t.Context(), w, "id-3", sig, "hi"); err != nil {
		t.Fatalf("Signal = %v", err)
	}

	if signal := driver.Signaled()[0]; signal.Signal != "note" || string(signal.Value) != `{"v":"hi"}` {
		t.Fatalf("Signal = %q, %s", signal.Signal, signal.Value)
	}

	if _, err := client.Start(t.Context(), w, "", "in"); !errors.Is(err, workflow.ErrInvalidID) {
		t.Fatalf("empty id error = %v", err)
	}

	existing, err := client.Start(t.Context(), w, "id-1", "in")

	if !errors.Is(err, workflow.ErrAlreadyStarted) || existing == nil || existing.ID() != "id-1" {
		t.Fatalf("duplicate Start = %v, %v", existing, err)
	}

	driver.FailNext(errors.New("down"))

	if failed, err := client.Start(t.Context(), w, "id-2", "in"); err == nil || failed != nil {
		t.Fatalf("failed Start = %v, %v; want nil run and error", failed, err)
	}

	if client.Driver() != workflow.Driver(driver) {
		t.Fatal("Driver does not return the driver")
	}

	if got, ok := client.DriverAs[*workflowtest.Fake](); !ok || got != driver {
		t.Fatal("DriverAs did not find the driver")
	}
}
