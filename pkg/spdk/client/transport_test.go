package client

import (
	"context"
	"encoding/json"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/longhorn/go-spdk-helper/pkg/jsonrpc"

	spdktypes "github.com/longhorn/go-spdk-helper/pkg/spdk/types"
)

// fakeTransportTarget mimics how spdk_tgt handles nvmf_create_transport: the "already exists"
// check happens when the RPC is received, but the transport only becomes visible after a delay.
type fakeTransportTarget struct {
	mu         sync.Mutex
	transports []spdktypes.NvmfTransport
	creates    atomic.Int32
	// createErr makes nvmf_create_transport add the transport but fail with this error, like spdk_tgt
	// does when it finds a duplicate only after the transport setup.
	createErr *jsonrpc.ResponseError
	// createFailsWithoutTransport makes the failing create leave no transport behind.
	createFailsWithoutTransport bool
}

func (f *fakeTransportTarget) handle(method string, _ json.RawMessage) (interface{}, *jsonrpc.ResponseError) {
	switch method {
	case "nvmf_get_transports":
		f.mu.Lock()
		defer f.mu.Unlock()
		return append([]spdktypes.NvmfTransport{}, f.transports...), nil
	case "nvmf_create_transport":
		// Count every request, including the ones rejected because the transport exists.
		f.creates.Add(1)
		f.mu.Lock()
		exists := len(f.transports) > 0
		f.mu.Unlock()
		if exists {
			return nil, nil
		}
		time.Sleep(50 * time.Millisecond)
		if f.createErr != nil && f.createFailsWithoutTransport {
			return nil, f.createErr
		}
		f.mu.Lock()
		f.transports = append(f.transports, spdktypes.NvmfTransport{Trtype: spdktypes.NvmeTransportTypeTCP})
		f.mu.Unlock()
		return true, f.createErr
	case "nvmf_subsystem_add_ns":
		return uint32(1), nil
	default:
		return true, nil
	}
}

// fakeRPCTarget answers the JSON-RPC requests of a fake spdk_tgt.
type fakeRPCTarget interface {
	handle(method string, params json.RawMessage) (interface{}, *jsonrpc.ResponseError)
}

func newFakeTransportClient(t *testing.T, target fakeRPCTarget) *Client {
	t.Helper()

	serverConn, clientConn := net.Pipe()
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = clientConn.Close()
	})

	go func() {
		decoder := json.NewDecoder(serverConn)
		encoder := json.NewEncoder(serverConn)
		var writeMu sync.Mutex
		for {
			var msg struct {
				ID     uint32          `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := decoder.Decode(&msg); err != nil {
				return
			}
			go func() {
				result, respErr := target.handle(msg.Method, msg.Params)
				writeMu.Lock()
				defer writeMu.Unlock()
				_ = encoder.Encode(&jsonrpc.Response{ID: msg.ID, Version: "2.0", Result: result, ErrorInfo: respErr})
			}()
		}
	}()

	// The JSON-RPC client goroutines only exit when their context is canceled.
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	return &Client{
		conn:    clientConn,
		jsonCli: jsonrpc.NewClient(ctx, clientConn),
	}
}

func TestStartExposeBdevCreatesOneTransportWhenCalledConcurrently(t *testing.T) {
	target := &fakeTransportTarget{}
	cli := newFakeTransportClient(t, target)

	const callers = 8
	errs := make(chan error, callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			if i%2 == 0 {
				errs <- cli.StartExposeBdev("nqn.test:"+string(rune('a'+i)), "bdev", "nguid", "10.0.0.1", "20001", spdktypes.NvmeTransportTypeTCP)
				return
			}
			errs <- cli.StartExposeBdevWithANAState("nqn.test:"+string(rune('a'+i)), "bdev", "nguid", "", "10.0.0.1", "20001", spdktypes.NvmeTransportTypeTCP,
				spdktypes.NvmfSubsystemListenerAnaStateOptimized, 0, 0)
		}(i)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("expose failed: %v", err)
		}
	}

	if got := target.creates.Load(); got != 1 {
		t.Fatalf("nvmf_create_transport was requested %d times, want 1", got)
	}
	if got := len(target.transports); got != 1 {
		t.Fatalf("target has %d transports, want 1", got)
	}
}

func TestEnsureNvmfTransport(t *testing.T) {
	tests := []struct {
		name        string
		newTarget   func() *fakeTransportTarget
		wantErr     bool
		wantCreates int32
	}{
		{
			name: "skips the create when a transport exists",
			newTarget: func() *fakeTransportTarget {
				return &fakeTransportTarget{transports: []spdktypes.NvmfTransport{{Trtype: spdktypes.NvmeTransportTypeTCP}}}
			},
			wantCreates: 0,
		},
		{
			name: "ignores a duplicate reported after the transport setup",
			newTarget: func() *fakeTransportTarget {
				return &fakeTransportTarget{createErr: &jsonrpc.ResponseError{
					Code:    -32603,
					Message: "Failed to add transport to tgt.(-17)",
				}}
			},
			wantCreates: 1,
		},
		{
			name: "returns the create error when no transport exists",
			newTarget: func() *fakeTransportTarget {
				return &fakeTransportTarget{
					createErr: &jsonrpc.ResponseError{
						Code:    -32603,
						Message: "Failed to create transport.",
					},
					createFailsWithoutTransport: true,
				}
			},
			wantErr:     true,
			wantCreates: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			target := tc.newTarget()
			cli := newFakeTransportClient(t, target)

			if err := cli.EnsureNvmfTransport(); (err != nil) != tc.wantErr {
				t.Fatalf("EnsureNvmfTransport error = %v, want error %v", err, tc.wantErr)
			}
			if got := target.creates.Load(); got != tc.wantCreates {
				t.Fatalf("nvmf_create_transport was requested %d times, want %d", got, tc.wantCreates)
			}
		})
	}
}

// fakeIobufTarget records the iobuf cache sizes of the transports created on a fake spdk_tgt
// with the given iobuf pools and poll groups.
type fakeIobufTarget struct {
	mu             sync.Mutex
	smallPoolCount uint64
	largePoolCount uint64
	pollGroupCount int
	created        []spdktypes.NvmfCreateTransportRequest
}

func (f *fakeIobufTarget) handle(method string, params json.RawMessage) (interface{}, *jsonrpc.ResponseError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch method {
	case "nvmf_get_transports":
		transports := []spdktypes.NvmfTransport{}
		for _, req := range f.created {
			transports = append(transports, spdktypes.NvmfTransport{Trtype: req.Trtype})
		}
		return transports, nil
	case "nvmf_create_transport":
		var req spdktypes.NvmfCreateTransportRequest
		if err := json.Unmarshal(params, &req); err != nil {
			return nil, &jsonrpc.ResponseError{Code: -32602, Message: jsonrpc.RespErrorMsg(err.Error())}
		}
		f.created = append(f.created, req)
		return true, nil
	case "framework_get_config":
		return []spdktypes.IobufConfigEntry{{
			Method: "iobuf_set_options",
			Params: spdktypes.IobufOptions{SmallPoolCount: f.smallPoolCount, LargePoolCount: f.largePoolCount},
		}}, nil
	case "nvmf_get_stats":
		pollGroups := make([]json.RawMessage, f.pollGroupCount)
		for i := range pollGroups {
			pollGroups[i] = json.RawMessage("{}")
		}
		return spdktypes.NvmfStats{PollGroups: pollGroups}, nil
	default:
		return true, nil
	}
}

func TestEnsureNvmfTransportTypeIobufCacheSize(t *testing.T) {
	tcp, rdma := spdktypes.NvmeTransportTypeTCP, spdktypes.NvmeTransportTypeRDMA
	// Zero cache sizes are omitted from the request, so SPDK uses its default (UINT32_MAX).
	type cacheSize struct{ small, large uint32 }
	tests := []struct {
		name         string
		enabledCount int
		order        []spdktypes.NvmeTransportType
		want         []cacheSize
	}{
		{"one enabled transport, TCP only", 1, []spdktypes.NvmeTransportType{tcp}, []cacheSize{{0, 0}}},
		{"one enabled transport, RDMA only", 1, []spdktypes.NvmeTransportType{rdma}, []cacheSize{{0, 0}}},
		{"one enabled transport, TCP then RDMA", 1, []spdktypes.NvmeTransportType{tcp, rdma}, []cacheSize{{0, 0}, {256, 32}}},
		{"two enabled transports, TCP then RDMA", 2, []spdktypes.NvmeTransportType{tcp, rdma}, []cacheSize{{256, 32}, {256, 32}}},
		{"two enabled transports, RDMA then TCP", 2, []spdktypes.NvmeTransportType{rdma, tcp}, []cacheSize{{256, 32}, {256, 32}}},
		{"two enabled transports, TCP only", 2, []spdktypes.NvmeTransportType{tcp}, []cacheSize{{256, 32}}},
	}

	defer SetEnabledNvmfTransportCount(1)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			SetEnabledNvmfTransportCount(tc.enabledCount)
			target := &fakeIobufTarget{smallPoolCount: 8192, largePoolCount: 1024, pollGroupCount: 8}
			cli := newFakeTransportClient(t, target)

			for _, trtype := range tc.order {
				if err := cli.EnsureNvmfTransportType(trtype); err != nil {
					t.Fatalf("EnsureNvmfTransportType(%v) failed: %v", trtype, err)
				}
			}
			if len(target.created) != len(tc.want) {
				t.Fatalf("created %d transports, want %d", len(target.created), len(tc.want))
			}
			for i, req := range target.created {
				if req.Trtype != tc.order[i] || req.IobufSmallCacheSize != tc.want[i].small || req.IobufLargeCacheSize != tc.want[i].large {
					t.Errorf("transport %d = %v %v/%v, want %v %v/%v", i, req.Trtype, req.IobufSmallCacheSize, req.IobufLargeCacheSize,
						tc.order[i], tc.want[i].small, tc.want[i].large)
				}
			}
		})
	}
}
