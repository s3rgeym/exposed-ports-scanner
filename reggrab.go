package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

type Catalog struct {
	Repositories []string `json:"repositories"`
}

type Manifest struct {
	Layers []struct {
		Digest string `json:"digest"`
	} `json:"layers"`
}

func main() {
	reg := flag.String("reg", "http://localhost:5000", "Registry URL")
	user := flag.String("user", "", "Auth user")
	pass := flag.String("pass", "", "Auth pass")
	img := flag.String("img", "", "Image name")
	tag := flag.String("tag", "latest", "Image tag")
	out := flag.String("o", "", "Output filename")
	flag.Parse()

	if len(flag.Args()) < 1 {
		fmt.Println("Usage: reggrab [flags] <ls|pull>")
		os.Exit(1)
	}

	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	}

	client := &http.Client{
		Transport: transport,
	}

	cmd := flag.Arg(0)
	switch cmd {
	case "ls":
		runLs(*reg, *user, *pass, client)
	case "pull":
		if *img == "" {
			fmt.Println("Error: -img is required")
			os.Exit(1)
		}
		finalOut := *out
		if finalOut == "" {
			finalOut = fmt.Sprintf("%s_%s.tar.gz", *img, *tag)
		}
		runPull(*reg, *img, *tag, *user, *pass, finalOut, client)
	default:
		fmt.Printf("Unknown command: %s\n", cmd)
	}
}

func runLs(reg, user, pass string, client *http.Client) {
	url := fmt.Sprintf("%s/v2/_catalog", reg)
	req, _ := http.NewRequest("GET", url, nil)
	if user != "" {
		req.SetBasicAuth(user, pass)
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Network error: %v\n", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		fmt.Printf("Registry returned error: %d\n", resp.StatusCode)
		return
	}

	var c Catalog
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		fmt.Printf("Decode error: %v\n", err)
		return
	}
	for _, repo := range c.Repositories {
		fmt.Println(repo)
	}
}

func runPull(reg, img, tag, user, pass, outName string, client *http.Client) {
	mURL := fmt.Sprintf("%s/v2/%s/manifests/%s", reg, img, tag)
	req, _ := http.NewRequest("GET", mURL, nil)
	req.Header.Set("Accept", "application/vnd.docker.distribution.manifest.v2+json")
	if user != "" {
		req.SetBasicAuth(user, pass)
	}

	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Connection error: %v\n", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		fmt.Printf("Manifest error: %d\n", resp.StatusCode)
		return
	}

	var m Manifest
	json.NewDecoder(resp.Body).Decode(&m)

	outFile, err := os.Create(outName)
	if err != nil {
		fmt.Printf("File error: %v\n", err)
		return
	}
	defer outFile.Close()

	gw := gzip.NewWriter(outFile)
	defer gw.Close()
	tw := tar.NewWriter(gw)
	defer tw.Close()

	for i, layer := range m.Layers {
		chunkID := layer.Digest[7:19]
		fmt.Printf("Downloading chunk %d/%d: %s\n", i+1, len(m.Layers), chunkID)

		bURL := fmt.Sprintf("%s/v2/%s/blobs/%s", reg, img, layer.Digest)
		bReq, _ := http.NewRequest("GET", bURL, nil)
		if user != "" {
			bReq.SetBasicAuth(user, pass)
		}

		bResp, err := client.Do(bReq)
		if err != nil || bResp.StatusCode != 200 {
			fmt.Printf("Chunk download failed\n")
			continue
		}

		gr, err := gzip.NewReader(bResp.Body)
		if err == nil {
			tr := tar.NewReader(gr)
			for {
				h, err := tr.Next()
				if err == io.EOF {
					break
				}
				if err != nil {
					break
				}
				tw.WriteHeader(h)
				if h.Typeflag == tar.TypeReg {
					io.Copy(tw, tr)
				}
			}
			gr.Close()
		}
		bResp.Body.Close()
	}
	fmt.Printf("Success! Saved to %s\n", outName)
}
