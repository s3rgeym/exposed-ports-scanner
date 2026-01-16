package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// ANSI Color codes
const (
	ColorReset  = "\033[0m"
	ColorRed    = "\033[31m"
	ColorGreen  = "\033[32m"
	ColorYellow = "\033[33m"
	ColorBlue   = "\033[34m"
)

// Default configurable values
const (
	DEFAULT_TIMEOUT     = 5 * time.Second
	DEFAULT_CONCURRENCY = 10
	PHP_FPM_SCRIPT_PATH = "index.php"
)

var (
	DOCKER_REGISTRY_PORTS = []string{"5000", "5001"}
	ELASTICSEARCH_PORTS   = []string{"9200", "9300"}
	REDIS_PORTS           = []string{"6379", "6380"}
	PHP_FPM_PORTS         = []string{"9000", "9001"}
)

// Finding represents a successful, insecure finding.
type Finding struct {
	Service  string `json:"service"`
	Host     string `json:"host"`
	Port     string `json:"port"`
	Protocol string `json:"protocol,omitempty"`
	Finding  string `json:"finding,omitempty"`
}

var findings chan<- Finding
var mainWg sync.WaitGroup // WaitGroup for main goroutine to wait for all performChecks
var timeout time.Duration

func colorize(color, format string, args ...interface{}) {
	message := fmt.Sprintf(format, args...)
	fmt.Fprintf(os.Stderr, "%s%s%s\n", color, message, ColorReset)
}

func logInfo(format string, args ...interface{})  { colorize(ColorBlue, format, args...) }
func logOk(format string, args ...interface{})    { colorize(ColorGreen, format, args...) }
func logError(format string, args ...interface{}) { colorize(ColorRed, format, args...) }
func logWarn(format string, args ...interface{})  { colorize(ColorYellow, format, args...) }

// --- Checkers ---

func checkHTTPService(wg *sync.WaitGroup, host, serviceName, path string, ports []string) {
	defer wg.Done()

	isLocal := host == "localhost" || host == "127.0.0.1" || strings.HasPrefix(host, "192.168.") || strings.HasPrefix(host, "10.") || strings.HasPrefix(host, "172.16.")

	for _, port := range ports {
		protocols := []string{"http"}
		if !isLocal {
			protocols = append(protocols, "https")
		}

		for _, protocol := range protocols {
			address := net.JoinHostPort(host, port)
			fullURL := fmt.Sprintf("%s://%s%s", protocol, address, path)

			logInfo("📡 Checking %s on %s://%s...", serviceName, protocol, address)

			tr := &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			}
			client := http.Client{
				Timeout:   timeout,
				Transport: tr,
			}

			req, err := http.NewRequest("GET", fullURL, nil)
			if err != nil {
				continue
			}

			resp, err := client.Do(req)
			if err != nil {
				logError("❌ %s on %s: Not reachable: %v", serviceName, address, err)
				continue
			}
			defer resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				finding := ""
				if serviceName == "Docker Registry" && resp.Header.Get("Docker-Distribution-Api-Version") != "" {
					finding = "Public Docker Registry"
				} else if serviceName == "Elasticsearch" {
					finding = "Public Elasticsearch"
				}

				if finding != "" {
					logOk("✅ Found %s on %s", finding, address)
					findings <- Finding{
						Service:  serviceName,
						Host:     host,
						Port:     port,
						Protocol: protocol,
						Finding:  finding,
					}
				}
			}
		}
	}
}

func checkRedis(wg *sync.WaitGroup, host string) {
	defer wg.Done()

	for _, port := range REDIS_PORTS {
		address := net.JoinHostPort(host, port)
		logInfo("📡 Checking Redis on %s...", address)

		conn, err := net.DialTimeout("tcp", address, timeout)
		if err != nil {
			logError("❌ Redis on %s: Connection failed: %v", address, err)
			continue
		}
		defer conn.Close()

		fmt.Fprintf(conn, "*1\r\n$4\r\nPING\r\n")
		reader := bufio.NewReader(conn)
		line, err := reader.ReadString('\n')
		if err != nil {
			continue
		}

		line = strings.TrimSpace(line)
		if len(line) > 0 && line[0] == '+' && line == "+PONG" {
			finding := "Redis open without authentication"
			logOk("✅ Found %s on %s", finding, address)
			findings <- Finding{
				Service: "Redis",
				Host:    host,
				Port:    port,
				Finding: finding,
			}
		}
	}
}

// --- PHP-FPM Checker ---
const (
	FCGI_VERSION_1     = 1
	FCGI_BEGIN_REQUEST = 1
	FCGI_PARAMS        = 4
	FCGI_STDIN         = 5
	FCGI_STDOUT        = 6
	FCGI_END_REQUEST   = 3
	FCGI_RESPONDER     = 1
)

type FCGIHeader struct {
	Version       uint8
	Type          uint8
	RequestID     uint16
	ContentLength uint16
	PaddingLength uint8
	Reserved      uint8
}

func makeFCGIHeader(t uint8, reqID uint16, contentLen int, paddingLen int) []byte {
	h := FCGIHeader{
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

func checkPhpFpm(wg *sync.WaitGroup, host string) {
	defer wg.Done()

	for _, port := range PHP_FPM_PORTS {
		address := net.JoinHostPort(host, port)
		logInfo("📡 Checking PHP-FPM on %s...", address)

		conn, err := net.DialTimeout("tcp", address, timeout)
		if err != nil {
			logError("❌ PHP-FPM on %s: Connection failed: %v", address, err)
			continue
		}
		defer conn.Close()

		reqID := uint16(1)

		beginBody := make([]byte, 8)
		binary.BigEndian.PutUint16(beginBody[:2], FCGI_RESPONDER)
		conn.Write(makeFCGIHeader(FCGI_BEGIN_REQUEST, reqID, 8, 0))
		conn.Write(beginBody)

		params := map[string]string{"SCRIPT_FILENAME": PHP_FPM_SCRIPT_PATH, "REQUEST_METHOD": "GET"}
		paramsBuf := new(bytes.Buffer)
		for k, v := range params {
			paramsBuf.WriteByte(uint8(len(k)))
			paramsBuf.WriteByte(uint8(len(v)))
			paramsBuf.WriteString(k)
			paramsBuf.WriteString(v)
		}
		conn.Write(makeFCGIHeader(FCGI_PARAMS, reqID, paramsBuf.Len(), 0))
		conn.Write(paramsBuf.Bytes())
		conn.Write(makeFCGIHeader(FCGI_PARAMS, reqID, 0, 0))
		conn.Write(makeFCGIHeader(FCGI_STDIN, reqID, 0, 0))

		header := FCGIHeader{}
		err = binary.Read(conn, binary.BigEndian, &header)
		if err == nil {
			finding := "Vulnerable / Open PHP-FPM"
			logOk("✅ Found %s on %s", finding, address)
			findings <- Finding{
				Service: "PHP-FPM",
				Host:    host,
				Port:    port,
				Finding: finding,
			}
		}
	}
}

func performChecks(host string) {
	defer mainWg.Done()
	logInfo("--- Starting checks for host: %s ---", host)

	var wg sync.WaitGroup
	wg.Add(4)
	go checkHTTPService(&wg, host, "Docker Registry", "/v2/", DOCKER_REGISTRY_PORTS)
	go checkHTTPService(&wg, host, "Elasticsearch", "/", ELASTICSEARCH_PORTS)
	go checkRedis(&wg, host)
	go checkPhpFpm(&wg, host)

	wg.Wait()
	logInfo("--- All checks for %s finished. ---", host)
}

func main() {
	singleURL := flag.String("u", "", "Single URL to scan (e.g., http://example.com)")
	urlsFile := flag.String("L", "", "File containing a list of URLs to scan.")
	outputFile := flag.String("o", "", "Output file for findings (jsonl). Defaults to stdout.")
	timeoutFlag := flag.Duration("t", DEFAULT_TIMEOUT, "Timeout for each check (e.g., 5s, 1m).")
	concurrency := flag.Int("c", DEFAULT_CONCURRENCY, "Concurrency level for scanning multiple URLs.")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options]", os.Args[0])
		fmt.Fprintf(os.Stderr, "  Exactly one of -u or -L must be provided.\n")
		fmt.Fprintf(os.Stderr, "Options:")
		flag.PrintDefaults()
	}
	flag.Parse()

	timeout = *timeoutFlag

	if (*singleURL != "" && *urlsFile != "") || (*singleURL == "" && *urlsFile == "") {
		flag.Usage()
		os.Exit(1)
	}

	var out *bufio.Writer
	if *outputFile != "" {
		f, err := os.Create(*outputFile)
		if err != nil {
			logError("Error creating output file: %v", err)
			os.Exit(1)
		}
		defer f.Close()
		out = bufio.NewWriter(f)
	} else {
		out = bufio.NewWriter(os.Stdout)
	}
	defer out.Flush()

	jsonEncoder := json.NewEncoder(out)
	resChan := make(chan Finding, 10)
	findings = resChan

	var resultWg sync.WaitGroup
	resultWg.Add(1)
	go func() {
		defer resultWg.Done()
		for r := range resChan {
			if err := jsonEncoder.Encode(r); err != nil {
				logError("Error writing json finding: %v", err)
			}
			out.Flush() // Flush after each write
		}
	}()

	if *singleURL != "" {
		mainWg.Add(1)
		go func() {
			parsedURL, err := url.ParseRequestURI(*singleURL)
			if err != nil || parsedURL.Host == "" {
				logError("Invalid URL provided: %s.", *singleURL)
				mainWg.Done()
				return
			}
			performChecks(parsedURL.Hostname())
		}()
	} else if *urlsFile != "" {
		file, err := os.Open(*urlsFile)
		if err != nil {
			logError("Error opening URL list file: %v", err)
			os.Exit(1)
		}
		defer file.Close()

		guard := make(chan struct{}, *concurrency)
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			rawURL := strings.TrimSpace(scanner.Text())
			if rawURL == "" {
				continue
			}

			guard <- struct{}{}
			mainWg.Add(1)
			go func(u string) {
				parsedURL, err := url.ParseRequestURI(u)
				if err != nil || parsedURL.Host == "" {
					logError("Invalid URL in file, skipping: %s", u)
					mainWg.Done()
					<-guard
					return
				}
				performChecks(parsedURL.Hostname())
				<-guard
			}(rawURL)
		}
		if err := scanner.Err(); err != nil {
			logError("Error reading URL list file: %v", err)
			os.Exit(1)
		}
	}

	mainWg.Wait()
	close(resChan)
	resultWg.Wait()

	logWarn("--- All scans finished. ---")
}
