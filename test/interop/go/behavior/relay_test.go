// The relay schedules complete frames only. All request/response bodies on the
// successful paths are produced by generated proxies and real TARS servers.
package behavior

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/TarsCloud/TarsGo/tars"
	"github.com/TarsCloud/TarsGo/tars/protocol/codec"
	"github.com/TarsCloud/TarsGo/tars/protocol/res/basef"
	"github.com/TarsCloud/TarsGo/tars/protocol/res/requestf"
	v1 "tars-interop-go/gen/interoptest"
)

const object = "InteropTest.ComplexServer.ComplexObj"

type relay struct {
	*testing.T
	obj            string
	listener       *net.TCPListener
	client, server net.Conn
	proxy          *v1.ComplexService
	ids            map[int32]bool
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func endpoint(host, port string) string {
	return object + "@tcp -h " + host + " -p " + port + " -t 5000"
}

func connect(t *testing.T, host, port string) *relay {
	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	must(t, err)
	t.Cleanup(func() { l.Close() })
	upstream, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 3*time.Second)
	must(t, err)
	t.Cleanup(func() { upstream.Close() })
	must(t, l.SetDeadline(time.Now().Add(5*time.Second)))
	obj := endpoint("127.0.0.1", strconv.Itoa(l.Addr().(*net.TCPAddr).Port))
	proxy := v1.NewComplexServiceClient(obj, tars.NewCommunicator())
	proxy.TarsSetTimeout(5000)
	return &relay{T: t, obj: obj, listener: l, server: upstream, proxy: proxy, ids: make(map[int32]bool)}
}

func frame(t *testing.T, c net.Conn) []byte {
	t.Helper()
	must(t, c.SetReadDeadline(time.Now().Add(4*time.Second)))
	var header [4]byte
	_, err := io.ReadFull(c, header[:])
	must(t, err)
	size := binary.BigEndian.Uint32(header[:])
	if size <= 4 || size > 10<<20 {
		t.Fatalf("bad frame length %d", size)
	}
	buf := make([]byte, size)
	copy(buf, header[:])
	_, err = io.ReadFull(c, buf[4:])
	must(t, err)
	return buf
}

func send(t *testing.T, c net.Conn, data []byte) {
	t.Helper()
	must(t, c.SetWriteDeadline(time.Now().Add(4*time.Second)))
	n, err := c.Write(data)
	must(t, err)
	if n != len(data) {
		t.Fatal(io.ErrShortWrite)
	}
}

// Accept exactly one client connection per case, even for the whole burst.
func (r *relay) request(kind int8, method string) (*requestf.RequestPacket, []byte) {
	r.Helper()
	if r.client == nil {
		conn, err := r.listener.Accept()
		must(r.T, err)
		r.client = conn
		r.Cleanup(func() { conn.Close() })
	}
	buf := frame(r.T, r.client)
	req := new(requestf.RequestPacket)
	must(r.T, req.ReadFrom(codec.NewReader(buf[4:])))
	if req.IVersion != basef.TARSVERSION || req.CPacketType != kind || req.SServantName != object ||
		req.SFuncName != method || req.IRequestId == 0 || r.ids[req.IRequestId] {
		r.Fatalf("invalid or duplicate request: %+v", req)
	}
	r.ids[req.IRequestId] = true
	return req, buf
}

func response(t *testing.T, data []byte) *requestf.ResponsePacket {
	t.Helper()
	res := new(requestf.ResponsePacket)
	must(t, res.ReadFrom(codec.NewReader(data[4:])))
	if res.IVersion != basef.TARSVERSION || res.CPacketType != basef.TARSNORMAL {
		t.Fatalf("unexpected response header: %+v", res)
	}
	return res
}

func (r *relay) forward() (*requestf.RequestPacket, []byte) {
	r.Helper()
	req, packet := r.request(basef.TARSNORMAL, "echoScalars")
	send(r.T, r.server, packet)
	data := frame(r.T, r.server)
	res := response(r.T, data)
	if res.IRequestId != req.IRequestId || res.IRet != 0 {
		r.Fatalf("request=%d response=%d iRet=%d desc=%q", req.IRequestId, res.IRequestId, res.IRet, res.SResultDesc)
	}
	return req, data
}

type result struct {
	code int32
	out  v1.LeafDetail
	err  error
}

func (r *relay) call(ctx context.Context, n int32) <-chan result {
	return r.callText(ctx, n, strconv.Itoa(int(n)))
}

func (r *relay) callText(ctx context.Context, n int32, text string) <-chan result {
	done := make(chan result, 1)
	go func() {
		var in v1.LeafDetail
		in.ResetDefault()
		in.IVal = n
		in.StrVal = text
		var res result
		res.code, res.err = r.proxy.EchoScalarsWithContext(ctx, &in, &res.out)
		done <- res
	}()
	return done
}

func receive(t *testing.T, done <-chan result) result {
	t.Helper()
	select {
	case res := <-done:
		return res
	case <-time.After(6 * time.Second):
		t.Fatal("proxy did not complete")
		return result{}
	}
}

func verify(t *testing.T, done <-chan result, n int32) {
	t.Helper()
	res := receive(t, done)
	must(t, res.err)
	if res.code != n || res.out.IVal != n+1 || res.out.StrVal != "echo:"+strconv.Itoa(int(n)) {
		t.Fatalf("call %d received code=%d out=%+v", n, res.code, res.out)
	}
}

func (r *relay) recoverCall(n int32) {
	r.Helper()
	done := r.call(context.Background(), n)
	_, data := r.forward()
	send(r.T, r.client, data)
	verify(r.T, done, n)
}
