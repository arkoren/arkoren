package launchdarklyfeature

import (
	"context"
	"testing"
	"time"

	ld "github.com/launchdarkly/go-server-sdk/v7"
	"github.com/launchdarkly/go-server-sdk/v7/ldcomponents"
	"github.com/launchdarkly/go-server-sdk/v7/testhelpers/ldtestdata"
)

// TestOptionsDeferNativeHookAndMergeLayers checks that construction never runs
// the native hook, that a later layer's non-zero field wins, and that the hook
// runs exactly once at Start.
func TestOptionsDeferNativeHookAndMergeLayers(t *testing.T) {
	t.Parallel()

	hooks := 0
	driver, err := New("sdk-test-key", {
		StartWait: time.Minute,
		SDK: func(config *ld.Config) {
			hooks++
			config.DataSource = ldtestdata.DataSource()
			config.Events = ldcomponents.NoEvents()
			config.Logging = ldcomponents.NoLogging()
		},
	}, {
		StartWait: time.Second,
	})

	if err != nil {
		t.Fatal(err)
	}

	if hooks != 0 || driver.startWait != time.Second {
		t.Fatal("native hook ran early or the later layer did not win")
	}

	if err := driver.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := driver.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})

	if hooks != 1 {
		t.Fatal("startup did not invoke the native hook once")
	}
}

// TestRequiredKeyIsValidated checks the key is rejected even with valid options.
func TestRequiredKeyIsValidated(t *testing.T) {
	t.Parallel()

	if _, err := New("", {
		StartWait: time.Second,
	}); err == nil {
		t.Fatal("empty SDK key accepted")
	}
}

// TestOmittedOptionsPreserveDefault checks that no layers and an empty layer
// leave the default start wait, and that a negative wait is kept as "do not wait".
func TestOmittedOptionsPreserveDefault(t *testing.T) {
	t.Parallel()

	for _, driver := range []func() (*Driver, error){
		func() (*Driver, error) { return New("sdk-test-key") },
		func() (*Driver, error) { return New("sdk-test-key", {}) },
	} {
		built, err := driver()

		if err != nil {
			t.Fatal(err)
		}

		if built.startWait != DefaultStartWait {
			t.Fatal("omission changed the default")
		}
	}

	driver, err := New("sdk-test-key", {
		StartWait: -1,
	})

	if err != nil || driver.startWait != -1 {
		t.Fatalf("negative wait = %v, err = %v", driver.startWait, err)
	}
}
