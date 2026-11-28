package dnsprobe

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeDNS answers every query on a local UDP port with rcode (3 is "no such
// name", 2 a server failure), or never when rcode is negative. It returns
// the address and the names it was asked.
func fakeDNS(t *testing.T, rcode int) (string, <-chan string) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	asked := make(chan string, 16)
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			q := buf[:n]
			name, end := question(q)
			select {
			case asked <- name:
			default:
			}
			if rcode < 0 || end < 0 {
				continue
			}
			// The query's ID and question, as an answer with no records.
			resp := append([]byte{}, q[:2]...)
			resp = append(resp, 0x81, 0x80|byte(rcode), 0, 1, 0, 0, 0, 0, 0, 0)
			resp = append(resp, q[12:end]...)
			_, _ = pc.WriteTo(resp, from)
		}
	}()
	return pc.LocalAddr().String(), asked
}

// question reads the name asked in a query and where its question ends.
func question(q []byte) (string, int) {
	var labels []string
	i := 12
	for i < len(q) && q[i] != 0 {
		l := int(q[i])
		if i+1+l > len(q) {
			return "", -1
		}
		labels = append(labels, string(q[i+1:i+1+l]))
		i += 1 + l
	}
	if i+5 > len(q) {
		return "", -1
	}
	return strings.Join(labels, ".") + ".", i + 5
}

func TestAnswersCountsNoSuchName(t *testing.T) {
	addr, asked := fakeDNS(t, 3)
	if err := Answers(context.Background(), addr, 2*time.Second); err != nil {
		t.Fatalf("a server saying the name does not exist is answering: %v", err)
	}
	if name := <-asked; !strings.HasPrefix(name, "homelab-dns-check-") || !strings.HasSuffix(name, ".example.com.") {
		t.Errorf("asked for %q", name)
	}
}

func TestAnswersFailsOnServerFailure(t *testing.T) {
	// What AdGuard Home says when it cannot reach its upstream.
	addr, _ := fakeDNS(t, 2)
	if err := Answers(context.Background(), addr, 2*time.Second); err == nil {
		t.Fatal("a SERVFAIL counted as answering")
	}
}

func TestAnswersFailsOnSilence(t *testing.T) {
	addr, _ := fakeDNS(t, -1)
	start := time.Now()
	if err := Answers(context.Background(), addr, 300*time.Millisecond); err == nil {
		t.Fatal("no answer counted as answering")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("waited %v, past its timeout", took)
	}
}

func TestAnswersFailsWithNothingListening(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := pc.LocalAddr().String()
	pc.Close()
	if err := Answers(context.Background(), addr, time.Second); err == nil {
		t.Fatal("a closed port counted as answering")
	}
}

func TestNameIsFreshEachTime(t *testing.T) {
	if a, b := Name(), Name(); a == b {
		t.Errorf("the same name twice: %s", a)
	}
}
