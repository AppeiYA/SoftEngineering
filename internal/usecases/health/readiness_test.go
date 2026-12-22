package health_test

import (
	"context"
	"errors"
	"testing"

	"github.com/seplatform/backend/internal/shared/customerrors"
	healthusecase "github.com/seplatform/backend/internal/usecases/health"
)

type fakePinger struct {
	err   error
	calls int
}

func (p *fakePinger) Ping(context.Context) error {
	p.calls++
	return p.err
}

func TestReadinessIsReadyWhenPingWorks(t *testing.T) {
	pinger := &fakePinger{}
	readiness := healthusecase.NewServiceReadiness(pinger)

	if err := readiness.Check(context.Background()); err != nil {
		t.Fatalf("check = %v, want nil", err)
	}
	if pinger.calls != 1 {
		t.Fatalf("ping calls = %d, want 1", pinger.calls)
	}
}

func TestReadinessIsUnavailableWhenPingFails(t *testing.T) {
	cause := errors.New("connection refused")
	readiness := healthusecase.NewServiceReadiness(&fakePinger{err: cause})

	err := readiness.Check(context.Background())
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if got := customerrors.KindOf(err); got != customerrors.KindUnavailable {
		t.Fatalf("kind = %s, want %s", got, customerrors.KindUnavailable)
	}
	if got := customerrors.CodeOf(err); got != "not_ready" {
		t.Fatalf("code = %q, want not_ready", got)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("error does not keep its cause: %v", err)
	}
}

func TestReadinessWithoutPingerIsUnavailable(t *testing.T) {
	readiness := healthusecase.NewServiceReadiness(nil)

	err := readiness.Check(context.Background())
	if got := customerrors.KindOf(err); got != customerrors.KindUnavailable {
		t.Fatalf("kind = %s, want %s", got, customerrors.KindUnavailable)
	}
}
