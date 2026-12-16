package behavior

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TarsCloud/TarsGo/tars"
	"github.com/TarsCloud/TarsGo/tars/protocol/codec"
	"github.com/TarsCloud/TarsGo/tars/protocol/res/basef"
	v2 "tars-interop-go/gen/evolution"
	v1 "tars-interop-go/gen/interoptest"
)

type target struct{ name, host, port, log string }

func TestMain(m *testing.M) {
	flag.Parse()
	// Keep test flags out of the TarsGo application flag parser.
	os.Args = os.Args[:1]
	os.Exit(m.Run())
}

func TestBehavior(t *testing.T) {
	dir := os.Getenv("RPC_LOG_DIR")
	targets := strings.Fields(os.Getenv("RPC_TARGETS"))
	if len(targets) == 0 || dir == "" {
		t.Skip("run via build.sh test-interop --behavior")
	}
	report, err := os.Create(filepath.Join(dir, "behavior.tsv"))
	must(t, err)
	defer report.Close()
	fmt.Fprintln(report, "client\tserver\tcase\tresult")
	cases := []struct {
		name string
		run  func(*testing.T, target)
	}{
		{"RPC-04-business-and-remote-error", remoteError},
		{"RPC-04-unknown-method", unknown},
		{"RPC-06-timeout-late", timeout},
		{"RPC-06-oneway", oneway},
		{"RPC-06-reverse-duplicate", reverse},
		{"EVO-01-02-04-schema", evolution},
	}
	for _, item := range targets {
		name, port, ok := strings.Cut(item, "=")
		if !ok {
			t.Fatal(item)
		}
		dst := target{name, os.Getenv("RPC_HOST"), port, filepath.Join(dir, name+"-server.log")}
		for _, c := range cases {
			status := "PASS"
			if !t.Run(name+"/"+c.name, func(t *testing.T) { c.run(t, dst) }) {
				status = "FAIL"
			}
			_, err = fmt.Fprintf(report, "go\t%s\t%s\t%s\n", name, c.name, status)
			must(t, err)
		}
	}
}

func remoteError(t *testing.T, d target) {
	r := connect(t, d.host, d.port)
	// A negative business return with the same number as a protocol error is valid.
	r.recoverCall(basef.TARSSERVERUNKNOWNERR)
	done := r.call(context.Background(), 7)
	_, data := r.forward()
	// Keep a valid successful body. The client must check iRet before decoding it.
	res := response(t, data)
	res.IRet = basef.TARSSERVERUNKNOWNERR
	res.SResultDesc = "injected server exception"
	b := codec.NewBuffer()
	must(t, res.WriteTo(b))
	packet := append(make([]byte, 4), b.ToBytes()...)
	binary.BigEndian.PutUint32(packet, uint32(len(packet)))
	send(t, r.client, packet)
	got := receive(t, done)
	var remote *tars.Error
	if !errors.As(got.err, &remote) || remote.Code != res.IRet || remote.Message != res.SResultDesc || got.out.StrVal != "" {
		t.Fatalf("expected remote error without out data, got %+v", got)
	}
	r.recoverCall(8)
}

func unknown(t *testing.T, d target) {
	// Use an independently generated proxy to call a renamed method on an old servant.
	r := connect(t, d.host, d.port)
	next := v2.NewNextServiceClient(r.obj, tars.NewCommunicator())
	next.TarsSetTimeout(3000)
	var in, out v2.Leaf
	in.ResetDefault()
	done := make(chan result, 1)
	go func() {
		_, err := next.RenamedEcho(&in, &out)
		done <- result{err: err}
	}()
	req, packet := r.request(basef.TARSNORMAL, "renamedEcho")
	send(t, r.server, packet)
	data := frame(t, r.server)
	res := response(t, data)
	// Go maps an unmatched dispatch to the generic application failure.
	valid := res.IRet == basef.TARSSERVERNOFUNCERR
	if d.name == "go" {
		valid = res.IRet == 1 && res.SResultDesc == "func mismatch"
	}
	if res.IRequestId != req.IRequestId || !valid {
		t.Fatalf("unexpected rejection id=%d iRet=%d message=%q", res.IRequestId, res.IRet, res.SResultDesc)
	}
	send(t, r.client, data)
	if got := receive(t, done); got.err == nil {
		t.Fatal("renamed method unexpectedly succeeded")
	}
	in.RenamedId = 19
	go func() {
		n, err := next.EchoScalars(&in, &out)
		done <- result{code: n, err: err}
	}()
	_, data = r.forward()
	send(t, r.client, data)
	got := receive(t, done)
	must(t, got.err)
	if got.code != 19 || out.RenamedId != 20 {
		t.Fatal("wrong result after rejection")
	}
}

func timeout(t *testing.T, d target) {
	r := connect(t, d.host, d.port)
	r.recoverCall(10)
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	done := r.call(ctx, 11)
	req, late := r.forward()
	if req.ITimeout <= 0 || req.ITimeout > 350 {
		t.Fatalf("bad timeout on wire: %d ms", req.ITimeout)
	}
	got := receive(t, done)
	elapsed := time.Since(start)
	if got.err == nil || !strings.Contains(got.err.Error(), "request timeout") || elapsed < 300*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("expected client deadline, got %v after %v", got.err, elapsed)
	}
	next := r.call(context.Background(), 12)
	_, data := r.forward()
	send(t, r.client, append(late, data...))
	verify(t, next, 12)
	r.recoverCall(13)
}

func oneway(t *testing.T, d target) {
	r := connect(t, d.host, d.port)
	count := func() int {
		data, err := os.ReadFile(d.log)
		must(t, err)
		return bytes.Count(data, []byte("RPC_ONEWAY_EXECUTED"))
	}
	before := count()
	var in, out v1.LeafDetail
	in.ResetDefault()
	in.StrVal = "interop-oneway-probe"
	done := make(chan error, 1)
	go func() { done <- r.proxy.EchoScalarsOneWayWithContext(context.Background(), &in, &out) }()
	_, packet := r.request(basef.TARSONEWAY, "echoScalars")
	// The proxy must return without a response, even before forwarding the frame.
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(time.Second):
		t.Fatal("oneway call waiting for reply")
	}
	send(t, r.server, packet)
	until := time.Now().Add(2 * time.Second)
	for count() == before && time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
	}
	if count() != before+1 {
		t.Fatal("oneway request did not execute exactly once")
	}
	r.recoverCall(20)
	must(t, r.server.SetReadDeadline(time.Now().Add(120*time.Millisecond)))
	var single [1]byte
	n, err := r.server.Read(single[:])
	var e net.Error
	if n != 0 || !errors.As(err, &e) || !e.Timeout() || count() != before+1 {
		t.Fatalf("unexpected response or disconnection after oneway: n=%d err=%v", n, err)
	}
}

func reverse(t *testing.T, d target) {
	r := connect(t, d.host, d.port)
	r.recoverCall(30)
	const burst = 16
	var calls [burst]<-chan result
	for i := range calls {
		calls[i] = r.call(context.Background(), int32(100+i))
	}
	ids := make([]int32, 0, burst)
	for range calls {
		req, data := r.request(basef.TARSNORMAL, "echoScalars")
		ids = append(ids, req.IRequestId)
		send(t, r.server, data)
	}
	responses := map[int32][]byte{}
	for range calls {
		data := frame(t, r.server)
		res := response(t, data)
		if res.IRet != 0 || responses[res.IRequestId] != nil {
			t.Fatalf("bad response id=%d iRet=%d", res.IRequestId, res.IRet)
		}
		responses[res.IRequestId] = data
	}
	// Do not release a single reply until all calls have arrived on one connection.
	var wire []byte
	for i := burst - 1; i >= 0; i-- {
		data := responses[ids[i]]
		if data == nil {
			t.Fatalf("missing response %d", ids[i])
		}
		wire = append(wire, data...)
		if i == burst-1 {
			wire = append(wire, data...)
		}
	}
	for i := 0; i < 4; i++ {
		send(t, r.client, wire[i:i+1])
	}
	send(t, r.client, wire[4:])
	for i, done := range calls {
		verify(t, done, int32(100+i))
	}
	r.recoverCall(31)
}

func evolution(t *testing.T, d target) {
	next := v2.NewNextServiceClient(endpoint(d.host, d.port), tars.NewCommunicator())
	next.TarsSetTimeout(3000)
	var in, out v2.Leaf
	in.ResetDefault()
	in.RenamedId = 42
	in.StrVal = "新字段"
	in.OptStr = "after-retired-tag"
	in.Added = "unknown-to-v1"
	in.Extra = map[string][]int32{"group": {7, -8}}
	n, err := next.EchoScalars(&in, &out)
	must(t, err)
	if n != 42 || out.RenamedId != 43 || out.StrVal != "echo:新字段" || out.OptStr != in.OptStr ||
		out.Added != "v2-default" || len(out.Extra) != 0 {
		t.Fatalf("bad v1 reply read by v2: %+v", out)
	}
	var flag bool
	var retired, status int32
	var value float32
	var text string
	n, err = next.CheckOptionalDefaults(&in, &flag, &retired, &value, &text, &status)
	must(t, err)
	if n != 42 || !flag || retired != -42 || value != 2.5 || text != in.OptStr || status != 2 {
		t.Fatalf("v1 defaults: %d %t %d %g %q %d", n, flag, retired, value, text, status)
	}
}

// A generated old writer must interoperate with the new reader even when the
// removed field was present. Incompatible schemas must reject that same input.
func TestSchema(t *testing.T) {
	var old v1.LeafDetail
	old.ResetDefault()
	old.IVal = 37
	old.OptNegInt = 777
	old.OptStatus = v1.StatusCode(1234)
	old.OptStr = "after"
	buf := codec.NewBuffer()
	must(t, old.WriteBlock(buf, 1))
	reader := func() *codec.Reader { return codec.NewReader(buf.ToBytes()) }
	var next v2.Leaf
	must(t, next.ReadBlock(reader(), 1, true))
	if next.RenamedId != 37 || next.OptStatus != 1234 || next.OptStr != "after" || next.Added != "v2-default" {
		t.Fatalf("bad upgrade: %+v", next)
	}
	if new(v2.RequiredAddition).ReadBlock(reader(), 1, true) == nil {
		t.Error("accepted missing required tag 201")
	}
	if new(v2.ChangedType).ReadBlock(reader(), 1, true) == nil {
		t.Error("accepted incompatible tag 5")
	}
	next.Extra = map[string][]int32{"added": {1, 2}}
	next.Added = "v2"
	buf = codec.NewBuffer()
	must(t, next.WriteBlock(buf, 1))
	var original v1.LeafDetail
	must(t, original.ReadBlock(reader(), 1, true))
	if original.IVal != 37 || original.OptStatus != 1234 || original.OptNegInt != -42 || original.OptStr != "after" {
		t.Fatalf("bad downgrade: %+v", original)
	}
}

// A default restored by a new reader must not become a present field on re-encode.
func TestOptionalPresence(t *testing.T) {
	var leaf v2.Leaf
	leaf.ResetDefault()
	check := func(want bool) {
		t.Helper()
		buf := codec.NewBuffer()
		must(t, leaf.WriteTo(buf))
		for _, tag := range []byte{12, 14, 15, 16, 17, 200} {
			present, _, err := codec.NewReader(buf.ToBytes()).SkipToNoCheck(tag, false)
			must(t, err)
			if present != want {
				t.Errorf("tag %d present=%t, want %t", tag, present, want)
			}
		}
	}
	check(false)
	leaf.OptBool, leaf.OptFloat, leaf.OptStr, leaf.OptStatus = false, 0, "", 0
	leaf.Added = ""
	leaf.Extra = map[string][]int32{"nested": {0}}
	check(true)
}
