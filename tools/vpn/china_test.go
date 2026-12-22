package vpn

import (
	"io"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"
)

// TestChinaGoesDirect proves the point of the China routes: with them on, a
// Chinese site reaches the network without touching the node. The node here
// is a dead port, so anything sent to it fails.
func TestChinaGoesDirect(t *testing.T) {
	if testing.Short() {
		t.Skip("needs the network")
	}
	c, err := startCore(Node{Proto: "SOCKS5", Host: "127.0.0.1", Port: 1},
		Options{DirectPrivate: true, DirectChina: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	proxyURL, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(c.HTTPPort))
	client := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
		Timeout:   8 * time.Second,
	}
	resp, err := client.Get("https://www.baidu.com")
	if err != nil {
		t.Fatalf("baidu through the core: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

// TestForeignGoesToNode is the other half: with the China routes off, the
// same request must fail, because the node is dead.
func TestForeignGoesToNode(t *testing.T) {
	if testing.Short() {
		t.Skip("needs the network")
	}
	c, err := startCore(Node{Proto: "SOCKS5", Host: "127.0.0.1", Port: 1},
		Options{DirectPrivate: true, DirectChina: false})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	proxyURL, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(c.HTTPPort))
	client := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
		Timeout:   6 * time.Second,
	}
	if resp, err := client.Get("https://www.baidu.com"); err == nil {
		resp.Body.Close()
		t.Fatal("the request reached the network without the node")
	}
}
