package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
)

// Константы FastCGI
const (
	FCGI_VERSION_1     = 1
	FCGI_BEGIN_REQUEST = 1
	FCGI_PARAMS        = 4
	FCGI_STDIN         = 5
	FCGI_STDOUT        = 6
	FCGI_END_REQUEST   = 3
	FCGI_RESPONDER     = 1
)

type Header struct {
	Version       uint8
	Type          uint8
	RequestID     uint16
	ContentLength uint16
	PaddingLength uint8
	Reserved      uint8
}

func makeHeader(t uint8, reqID uint16, contentLen int, paddingLen int) []byte {
	h := Header{
		Version:       FCGI_VERSION_1,
		Type:          t,
		RequestID:     reqID,
		ContentLength: uint16(contentLen),
		PaddingLength: uint8(paddingLen),
	}
	buf := new(bytes.Buffer)
	binary.Write(buf, binary.BigEndian, h)
	return buf.Bytes()
}

func sendRequest(address string, scriptPath string) error {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}
	defer conn.Close()

	reqID := uint16(1)

	// 1. Begin Request
	beginBody := make([]byte, 8)
	binary.BigEndian.PutUint16(beginBody[:2], FCGI_RESPONDER)
	// Остальные 6 байт зарезервированы (нули)
	if _, err := conn.Write(makeHeader(FCGI_BEGIN_REQUEST, reqID, 8, 0)); err != nil {
		return err
	}
	if _, err := conn.Write(beginBody); err != nil {
		return err
	}

	// 2. Params
	params := map[string]string{
		"SCRIPT_FILENAME": scriptPath,
		"REQUEST_METHOD":  "GET",
		"REMOTE_ADDR":     "127.0.0.1",
	}

	paramsBuf := new(bytes.Buffer)
	for k, v := range params {
		// Кодирование длины (упрощенное для длин < 128)
		paramsBuf.WriteByte(uint8(len(k)))
		paramsBuf.WriteByte(uint8(len(v)))
		paramsBuf.WriteString(k)
		paramsBuf.WriteString(v)
	}

	if _, err := conn.Write(makeHeader(FCGI_PARAMS, reqID, paramsBuf.Len(), 0)); err != nil {
		return err
	}
	if _, err := conn.Write(paramsBuf.Bytes()); err != nil {
		return err
	}
	// Пустой пакет PARAMS для завершения списка
	if _, err := conn.Write(makeHeader(FCGI_PARAMS, reqID, 0, 0)); err != nil {
		return err
	}

	// 3. Stdin (empty)
	if _, err := conn.Write(makeHeader(FCGI_STDIN, reqID, 0, 0)); err != nil {
		return err
	}

	// 4. Read Response
	var response bytes.Buffer
	for {
		header := Header{}
		err := binary.Read(conn, binary.BigEndian, &header)
		if err != nil {
			if err == io.EOF {
				break
			}
			return err
		}

		content := make([]byte, header.ContentLength)
		if _, err := io.ReadFull(conn, content); err != nil {
			return err
		}
		// Пропускаем padding
		if header.PaddingLength > 0 {
			padding := make([]byte, header.PaddingLength)
			io.ReadFull(conn, padding)
		}

		if header.Type == FCGI_STDOUT {
			response.Write(content)
		} else if header.Type == FCGI_END_REQUEST {
			break
		}
	}

	fmt.Println(response.String())
	return nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run main.go <address:port> [script_path]")
		os.Exit(1)
	}

	addr := os.Args[1]
	path := "index.php"
	if len(os.Args) > 2 {
		path = os.Args[2]
	}

	if err := sendRequest(addr, path); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
