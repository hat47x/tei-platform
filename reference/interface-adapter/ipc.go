package interfaceadapter

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
)

const maxIPCFrame = 1 << 20

// IPCServer is the Desktop transport adapter. The Principal is fixed by the
// host when the server is composed; the message cannot carry or change it.
// This is a typed local IPC boundary, not Wails or WebView.
type IPCServer struct {
	Core      Core
	Principal Principal
	mu        sync.Mutex
	invoked   int
}

// ServeConn reads length-prefixed JSON requests and writes typed results until
// the peer closes the connection.
func (s *IPCServer) ServeConn(conn net.Conn) error {
	defer conn.Close()
	for {
		var request Request
		if err := readIPCFrame(conn, &request); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		s.mu.Lock()
		s.invoked++
		s.mu.Unlock()
		result := s.Core.Invoke(context.Background(), s.Principal, request)
		if err := writeIPCFrame(conn, result); err != nil {
			return err
		}
	}
}

// Invocations is the number of messages that reached Core.
func (s *IPCServer) Invocations() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.invoked
}

// IPCAdapter is the client side of the Desktop adapter. A frame does not name the
// request it answers, so one connection carries one call at a time.
type IPCAdapter struct {
	Conn net.Conn
}

// Execute sends one typed request and reads the typed result. When the answer is
// lost it returns the error together with a failure whose effect is unknown. It
// then closes the connection, also after an answer that contradicts itself or the
// request: a late answer, or the rest of a request sent in part, must not be read
// as part of the next call.
func (a IPCAdapter) Execute(request Request) (Result, error) {
	frame, err := encodeIPCFrame(request)
	if err != nil {
		return notSent(err)
	}
	if _, err := a.Conn.Write(frame); err != nil {
		_ = a.Conn.Close()
		return answerLost(err.Error()), err
	}
	var result Result
	if err := readIPCFrame(a.Conn, &result); err != nil {
		_ = a.Conn.Close()
		return answerLost(err.Error()), err
	}
	if !result.answers(request) {
		_ = a.Conn.Close()
		return answerLost("the peer sent no result for this request"), nil
	}
	return result, nil
}

func writeIPCFrame(w io.Writer, value any) error {
	frame, err := encodeIPCFrame(value)
	if err != nil {
		return err
	}
	_, err = w.Write(frame)
	return err
}

func encodeIPCFrame(value any) ([]byte, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxIPCFrame {
		return nil, fmt.Errorf("interface adapter: IPC frame is too large")
	}
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(encoded))), encoded...), nil
}

func readIPCFrame(r io.Reader, value any) error {
	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return err
	}
	length := int(binary.BigEndian.Uint32(header))
	if length <= 0 || length > maxIPCFrame {
		return fmt.Errorf("interface adapter: invalid IPC frame length %d", length)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return err
	}
	return json.Unmarshal(payload, value)
}
