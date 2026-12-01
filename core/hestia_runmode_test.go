package hestia

import (
	"context"
	"testing"

	"github.com/asaidimu/hestia/core/runtime"
)

type bindStub struct{ addr string }

func (s bindStub) Start(bool)                     {}
func (s bindStub) Restart(bool)                   {}
func (s bindStub) Shutdown(context.Context) error { return nil }
func (s bindStub) BindAddr() string               { return s.addr }

func TestValidateLocalInterfaces(t *testing.T) {
	tests := []struct {
		name    string
		addr    string
		wantErr bool
	}{
		{name: "loopback v4", addr: "127.0.0.1:8090"},
		{name: "loopback v6", addr: "[::1]:8090"},
		{name: "all interfaces", addr: ":8090", wantErr: true},
		{name: "lan address", addr: "192.168.1.10:8090", wantErr: true},
		{name: "invalid", addr: "not-an-addr", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateLocalInterfaces([]runtime.Interface{bindStub{addr: tt.addr}})
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
